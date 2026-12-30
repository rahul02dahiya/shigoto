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

func TestNativeProcessApprovalAndRetainedChanges(t *testing.T) {
	for _, provider := range []string{"codex", "agy"} {
		t.Run(provider, func(t *testing.T) {
			testNativeProcess(t, provider)
		})
	}
}

func testNativeProcess(t *testing.T, provider string) {
	t.Helper()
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
	executable := filepath.Join(t.TempDir(), "native-fixture")
	script := "#!/bin/sh\ngrep -q 'bound-note-fixture' || exit 22\nprintf fixture > result.txt\nprintf '%s\\n' '{\"type\":\"turn.completed\"}'\n"
	if provider == "agy" {
		script = "#!/bin/sh\ngrep -q 'bound-note-fixture' || exit 22\nprintf fixture > result.txt\nprintf '{\"event\":\"init\",\"init\":{\"cwd\":\"%s\",\"permission_mode\":\"request-review\"}}\\n' \"$PWD\"\nprintf '%s\\n' '{\"event\":\"result\",\"result\":{\"status\":\"SUCCESS\",\"response\":\"done\",\"num_turns\":1}}'\n"
	}
	if err := os.WriteFile(executable, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Service{Store: db, Config: config.Config{Main: config.Main{MaxParallel: 1, MaxPerProject: 1, Projects: []config.Project{{ID: "test", Root: root, Source: "local"}}}, Agents: []config.Agent{{ID: "native", Enabled: true, Adapter: "native-cli-v1", Provider: provider, AuthMode: "session", NativeTrust: true, Command: executable, SupportedModes: []string{"code"}}}, Modes: []config.Mode{{ID: "code", WritesWorkspace: true, RequiresApproval: true}}}}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateDraft(ctx, "test", "@agent:native @mode:code synthetic only")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.ProcessPlan(ctx, task.ID, base, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Markdown, "Native CLI") || !strings.Contains(p.Markdown, "may cost money") {
		t.Fatal(p.Markdown)
	}
	if err = s.RunProcess(ctx, task.ID, p.Hash, t.TempDir(), time.Second); err == nil {
		t.Fatal("unapproved run")
	}
	data := t.TempDir()
	if err = os.Chmod(data, 0700); err != nil {
		t.Fatal(err)
	}
	path, err := s.ExportPlan(ctx, task.ID, data)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, append(raw, []byte("bound-note-fixture")...), 0600); err != nil {
		t.Fatal(err)
	}
	previous := p.Hash
	p, err = s.ImportPlan(ctx, task.ID, data)
	if err != nil {
		t.Fatal(err)
	}
	if p.Hash == previous || s.ApproveProcess(ctx, task.ID, previous) == nil {
		t.Fatal("stale native plan approval accepted")
	}
	if err = s.ApproveProcess(ctx, task.ID, p.Hash); err != nil {
		t.Fatal(err)
	}
	if err = s.RunProcess(ctx, task.ID, p.Hash, t.TempDir(), 5*time.Second); err != nil {
		t.Fatal(err)
	}
	current, err := db.Get(ctx, task.ID)
	if err != nil || current.State != domain.Completed || current.GitState != "uncommitted" {
		t.Fatalf("%+v %v", current, err)
	}
	run, err := db.GetRun(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(run.Workspace, "result.txt")); err != nil || string(b) != "fixture" {
		t.Fatal("missing retained result")
	}
	if _, err = os.Stat(filepath.Join(root, "result.txt")); !os.IsNotExist(err) {
		t.Fatal("original checkout changed")
	}
	if git("rev-parse", "HEAD") != base {
		t.Fatal("original branch advanced")
	}
}
