//go:build linux

package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/agents"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

func TestRetainedProcessReviewCommitEndToEnd(t *testing.T) {
	if _, err := agents.VerifySandbox(); err != nil {
		t.Skipf("sandbox unavailable: %v", err)
	}
	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("synthetic Python wrapper requires system Python")
	}
	ctx := context.Background()
	root := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		b, e := exec.Command("/usr/bin/git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatalf("%v %s", e, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.invalid")
	if err := os.WriteFile(filepath.Join(root, "original.txt"), []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", "original.txt")
	git("commit", "-m", "fixture")
	base := git("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(root, "original.txt"), []byte("dirty original"), 0600); err != nil {
		t.Fatal(err)
	}
	coder, err := filepath.Abs("../../examples/wrappers/offline_fixture.py")
	if err != nil {
		t.Fatal(err)
	}
	reviewer, err := filepath.Abs("../../examples/wrappers/offline_review_fixture.py")
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cfg := config.Config{Main: config.Main{MaxParallel: 2, MaxPerProject: 1, Notifications: false, Projects: []config.Project{{ID: "test", Root: root, Source: "local"}}}, Agents: []config.Agent{
		{ID: "coder", Enabled: true, Adapter: "process-jsonl-v1", Command: coder, PromptTransport: "stdin-json", OutputProtocol: "shigoto-jsonl-v1", SupportedModes: []string{"code", "review"}},
		{ID: "reviewer", Enabled: true, Adapter: "process-jsonl-v1", Command: reviewer, PromptTransport: "stdin-json", OutputProtocol: "shigoto-jsonl-v1", SupportedModes: []string{"review"}},
		{ID: "same-wrapper", Enabled: true, Adapter: "process-jsonl-v1", Command: coder, PromptTransport: "stdin-json", OutputProtocol: "shigoto-jsonl-v1", SupportedModes: []string{"review"}},
	}, Modes: []config.Mode{{ID: "code", WritesWorkspace: true, RequiresApproval: true}, {ID: "review", RequiresApproval: true}}}
	s := Service{Config: cfg, Store: db}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateDraft(ctx, "test", "@agent:coder @mode:code create deterministic fixture")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.ProcessPlan(ctx, task.ID, base, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ApproveProcess(ctx, task.ID, p.Hash); err != nil {
		t.Fatal(err)
	}
	err = s.RunProcess(ctx, task.ID, p.Hash, t.TempDir(), 10*time.Second)
	run, runErr := db.GetRun(ctx, task.ID)
	if err != nil {
		if runErr == nil && strings.Contains(run.Logs, "bwrap:") && (strings.Contains(run.Logs, "Operation not permitted") || strings.Contains(run.Logs, "user namespaces")) {
			t.Skip("sandbox not permitted; no unsafe fallback")
		}
		t.Fatalf("run failed: %v %+v %v", err, run, runErr)
	}
	if runErr != nil {
		t.Fatal(runErr)
	}
	current, err := db.Get(ctx, task.ID)
	if err != nil || current.State != domain.Completed || current.GitState != "uncommitted" || current.ReviewState != "pending" {
		t.Fatalf("%+v %v", current, err)
	}
	notice, err := db.Notice(ctx, task.ID)
	if err != nil || notice != "disabled" {
		t.Fatalf("notice %q %v", notice, err)
	}
	if _, _, err = s.CommitPreview(ctx, task.ID, "must not commit"); err == nil {
		t.Fatal("committed before independent review")
	}
	for _, id := range []string{"coder", "same-wrapper", "missing"} {
		if _, err = s.ReviewPlan(ctx, task.ID, id); err == nil {
			t.Fatalf("invalid reviewer %s accepted", id)
		}
	}
	current, err = db.Get(ctx, task.ID)
	if err != nil || current.ReviewState != "pending" {
		t.Fatal("unavailable reviewer did not stay pending")
	}
	rr, err := s.ReviewPlan(ctx, task.ID, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RunReview(ctx, task.ID, rr.Hash, time.Second); err == nil {
		t.Fatal("review ran without approval")
	}
	if err = s.ApproveReview(ctx, task.ID, "stale"); err == nil {
		t.Fatal("stale review hash approved")
	}
	if err = s.ApproveReview(ctx, task.ID, rr.Hash); err != nil {
		t.Fatal(err)
	}
	if err = s.RunReview(ctx, task.ID, rr.Hash, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	current, err = db.Get(ctx, task.ID)
	if err != nil || current.ReviewState != "accepted" || current.State != domain.Completed || current.GitState != "uncommitted" {
		t.Fatalf("%+v %v", current, err)
	}
	path := filepath.Join(run.Workspace, "shigoto-offline-fixture.txt")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("modified after review"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.CommitPreview(ctx, task.ID, "stale review"); err == nil {
		t.Fatal("stale review allowed commit")
	}
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	c, _, err := s.CommitPreview(ctx, task.ID, "fixture: local explicit approval")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CommitLocal(ctx, task.ID, "wrong"); err == nil {
		t.Fatal("wrong approval hash committed")
	}
	sha, err := s.CommitLocal(ctx, task.ID, c.Hash)
	if err != nil || len(sha) != 40 {
		t.Fatalf("commit %q %v", sha, err)
	}
	current, err = db.Get(ctx, task.ID)
	if err != nil || current.GitState != "committed" || current.State != domain.Completed {
		t.Fatalf("%+v %v", current, err)
	}
	if git("rev-parse", "HEAD") != base || git("branch", "--show-current") != "main" {
		t.Fatal("original branch changed")
	}
	b, err := os.ReadFile(filepath.Join(root, "original.txt"))
	if err != nil || string(b) != "dirty original" {
		t.Fatal("original checkout changed")
	}
	if git("rev-parse", run.Branch) != sha {
		t.Fatal("retained branch commit mismatch")
	}
}
