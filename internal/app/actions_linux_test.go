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

func TestNativeReviewVerdictStrict(t *testing.T) {
	snapshot := strings.Repeat("a", 64)
	valid := `{"snapshot_hash":"` + snapshot + `","verdict":"approve"}`
	if result, err := nativeReviewVerdict(valid, snapshot); err != nil || result != "approve" {
		t.Fatalf("valid verdict: %q %v", result, err)
	}
	if result, err := nativeReviewVerdict(strings.Replace(valid, "approve", "changes_requested", 1), snapshot); err != nil || result != "changes_requested" {
		t.Fatalf("valid changes requested: %q %v", result, err)
	}
	for _, input := range []string{
		"approve", valid + " prose", valid + valid,
		strings.Replace(valid, "approve", "app\rrove", 1),
		strings.Replace(valid, snapshot, "wrong", 1),
		strings.Replace(valid, "approve", "maybe", 1),
		strings.Replace(valid, "{", `{"verdict":"changes_requested",`, 1),
		strings.Replace(valid, "{", `{"extra":true,`, 1),
	} {
		if _, err := nativeReviewVerdict(input, snapshot); err == nil {
			t.Fatal("accepted malformed or stale verdict")
		}
	}
}

func TestNativeIndependentReview(t *testing.T) {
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
	git("commit", "--allow-empty", "-m", "fixture")
	base := git("rev-parse", "HEAD")
	dir := t.TempDir()
	coder := filepath.Join(dir, "coder")
	reviewer := filepath.Join(dir, "reviewer")
	sameProvider := filepath.Join(dir, "same-provider")
	coderBody := "#!/bin/sh\ncat >/dev/null\nprintf fixture > result.txt\nprintf '%s\\n' '{\"type\":\"turn.completed\"}'\n"
	// The fixture extracts the snapshot string from the approved stdin prompt,
	// checks Claude's read-only mode and returns its structured response.
	reviewBody := `#!/bin/sh
case "$*" in *"--permission-mode plan"*) ;; *) exit 9;; esac
input=$(cat)
snapshot=$(printf '%s' "$input" | sed -n 's/.*"snapshot_hash":"\([a-f0-9]*\)".*/\1/p' | head -n1)
test -n "$snapshot" || exit 8
printf '{"type":"result","subtype":"success","result":"{\\"snapshot_hash\\":\\"%s\\",\\"verdict\\":\\"approve\\"}"}\n' "$snapshot"
`
	for path, body := range map[string]string{coder: coderBody, reviewer: reviewBody, sameProvider: "#!/bin/sh\nexit 0\n"} {
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	native := func(id, provider, command string) config.Agent {
		return config.Agent{ID: id, Enabled: true, Adapter: "native-cli-v1", Provider: provider, Command: command, NativeTrust: true, AuthMode: "session", SupportedModes: []string{"code", "review"}}
	}
	cfg := config.Config{Main: config.Main{MaxParallel: 2, MaxPerProject: 1, Projects: []config.Project{{ID: "test", Root: root, Source: "local"}}}, Agents: []config.Agent{
		native("coder", "codex", coder), native("reviewer", "claude", reviewer),
		native("same-provider", "codex", sameProvider), native("same-executable", "claude", coder),
	}, Modes: []config.Mode{{ID: "code", WritesWorkspace: true, RequiresApproval: true}, {ID: "review", RequiresApproval: true}}}
	s := Service{Config: cfg, Store: db}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateDraft(ctx, "test", "@agent:coder @mode:code native review fixture")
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
	if err = s.RunProcess(ctx, task.ID, p.Hash, t.TempDir(), 10*time.Second); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"coder", "same-provider", "same-executable"} {
		if _, err = s.ReviewPlan(ctx, task.ID, id); err == nil {
			t.Fatalf("accepted non-independent %s", id)
		}
	}
	r, err := s.ReviewPlan(ctx, task.ID, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Markdown, "may cost money") {
		t.Fatal("missing native approval disclosure")
	}
	if err = s.RunReview(ctx, task.ID, r.Hash, time.Second); err == nil {
		t.Fatal("ran without approval")
	}
	if err = s.ApproveReview(ctx, task.ID, r.Hash); err != nil {
		t.Fatal(err)
	}
	run, err := db.GetRun(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(run.Workspace, "result.txt")
	if err = os.WriteFile(file, []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.RunReview(ctx, task.ID, r.Hash, time.Second); err == nil {
		t.Fatal("stale snapshot ran")
	}
	if err = os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.RunReview(ctx, task.ID, r.Hash, 10*time.Second); err != nil {
		t.Fatal(err)
	}
	current, err := db.Get(ctx, task.ID)
	if err != nil || current.ReviewState != "accepted" || current.GitState != "uncommitted" {
		t.Fatalf("%+v %v", current, err)
	}
	if git("rev-parse", "HEAD") != base {
		t.Fatal("automatic commit occurred")
	}
	// A native fixture that ignores read-only provider flags and changes files
	// must never obtain an accepted review, even with a valid verdict.
	if err = os.WriteFile(reviewer, []byte(strings.Replace(reviewBody, "input=$(cat)", "printf mutated > result.txt\ninput=$(cat)", 1)), 0700); err != nil {
		t.Fatal(err)
	}
	r, err = s.ReviewPlan(ctx, task.ID, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ApproveReview(ctx, task.ID, r.Hash); err != nil {
		t.Fatal(err)
	}
	if err = s.RunReview(ctx, task.ID, r.Hash, 10*time.Second); err == nil {
		t.Fatal("mutated snapshot accepted")
	}
	current, err = db.Get(ctx, task.ID)
	if err != nil || current.ReviewState != "pending" {
		t.Fatalf("%+v %v", current, err)
	}
}
