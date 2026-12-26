//go:build linux

package app

import (
	"context"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProcessApprovalBindsWrapperAndReview(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if _, err := os.Stat("/usr/bin/git"); err != nil {
		t.Skip("git not available")
	}
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("/usr/bin/git", append([]string{"-C", root}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git: %v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	git("config", "user.email", "fixture@example.invalid")
	git("config", "user.name", "Fixture")
	git("commit", "--allow-empty", "-m", "fixture")
	sha := git("rev-parse", "HEAD")
	wrapper := filepath.Join(t.TempDir(), "fixture.sh")
	first := []byte("#!/bin/sh\nexit 0\n")
	if err := os.WriteFile(wrapper, first, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Service{Store: db, Config: config.Config{Main: config.Main{MaxParallel: 1, MaxPerProject: 1, Projects: []config.Project{{ID: "demo", Root: root, Source: "local"}}}, Agents: []config.Agent{{ID: "offline", Enabled: true, Adapter: "process-jsonl-v1", Command: wrapper, PromptTransport: "stdin-json", OutputProtocol: "shigoto-jsonl-v1", SupportedModes: []string{"code"}}}, Modes: []config.Mode{{ID: "code", WritesWorkspace: true, RequiresApproval: true}}}}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	newTask := func() (domain.Task, store.Plan) {
		t.Helper()
		task, e := s.CreateDraft(ctx, "demo", "@agent:offline @mode:code Change fixture")
		if e != nil {
			t.Fatal(e)
		}
		p, e := s.ProcessPlan(ctx, task.ID, sha, true)
		if e != nil {
			t.Fatal(e)
		}
		return task, p
	}
	task, p := newTask()
	if err = s.RunProcess(ctx, task.ID, p.Hash, t.TempDir(), time.Second); err == nil {
		t.Fatal("unapproved run accepted")
	}
	if err = os.WriteFile(wrapper, []byte("#!/bin/sh\nexit 3\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = s.ApproveProcess(ctx, task.ID, p.Hash); err == nil {
		t.Fatal("changed wrapper approved")
	}
	if err = os.WriteFile(wrapper, first, 0700); err != nil {
		t.Fatal(err)
	}
	if err = s.ApproveProcess(ctx, task.ID, p.Hash); err != nil {
		t.Fatal(err)
	}
	current, err := db.Get(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	runID, err := db.StartProcess(ctx, current, p.Hash, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	other, otherPlan := newTask()
	if err = s.ApproveProcess(ctx, other.ID, otherPlan.Hash); err != nil {
		t.Fatal(err)
	}
	second, err := db.Get(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.StartProcess(ctx, second, otherPlan.Hash, 1, 1); err == nil {
		t.Fatal("concurrency limit bypassed")
	}
	if err = db.FinishProcess(ctx, task.ID, runID, domain.Completed, 0, 3, "uncommitted", "fixture", ""); err != nil {
		t.Fatal(err)
	}
	got, err := db.Get(ctx, task.ID)
	if err != nil || got.ReviewState != "pending" || got.GitState != "uncommitted" {
		t.Fatalf("%+v %v", got, err)
	}
	evidence, err := db.GetRun(ctx, task.ID)
	if err != nil || !evidence.ExitCode.Valid || evidence.ExitCode.Int64 != 0 {
		t.Fatalf("%+v %v", evidence, err)
	}
	if _, err = db.StartProcess(ctx, second, otherPlan.Hash, 1, 1); err != nil {
		t.Fatal("released slot not available", err)
	}
}
