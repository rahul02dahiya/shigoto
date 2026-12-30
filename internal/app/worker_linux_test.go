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

	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

func TestWorkerDispatchesOnlyApprovedJobsAcrossProjects(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	roots := []string{t.TempDir(), t.TempDir()}
	bases := []string{}
	for _, root := range roots {
		git := func(args ...string) string {
			b, e := exec.Command("/usr/bin/git", append([]string{"-C", root}, args...)...).CombinedOutput()
			if e != nil {
				t.Fatalf("git: %v %s", e, b)
			}
			return strings.TrimSpace(string(b))
		}
		git("init", "-b", "main")
		git("config", "user.name", "Fixture")
		git("config", "user.email", "fixture@example.invalid")
		git("commit", "--allow-empty", "-m", "base")
		bases = append(bases, git("rev-parse", "HEAD"))
	}
	script := filepath.Join(t.TempDir(), "fixture")
	if e := os.WriteFile(script, []byte("#!/bin/sh\ncat >/dev/null\nsleep 2\nprintf '%s\\n' '{\"type\":\"turn.completed\"}'\n"), 0700); e != nil {
		t.Fatal(e)
	}
	db, e := store.Open(ctx, filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := Service{Store: db, Config: config.Config{Main: config.Main{MaxParallel: 2, MaxPerProject: 1, Projects: []config.Project{{ID: "one", Root: roots[0], Source: "local"}, {ID: "two", Root: roots[1], Source: "local"}}}, Agents: []config.Agent{{ID: "native", Enabled: true, Adapter: "native-cli-v1", Provider: "codex", AuthMode: "session", NativeTrust: true, Command: script, SupportedModes: []string{"plan"}}}, Modes: []config.Mode{{ID: "plan", RequiresApproval: true}}}}
	if e = s.RegisterProjects(ctx); e != nil {
		t.Fatal(e)
	}
	mk := func(project, base string, approve bool) string {
		task, e := s.CreateDraft(ctx, project, "@agent:native @mode:plan synthetic")
		if e != nil {
			t.Fatal(e)
		}
		p, e := s.ProcessPlan(ctx, task.ID, base, false)
		if e != nil {
			t.Fatal(e)
		}
		if approve {
			if e = s.ApproveProcess(ctx, task.ID, p.Hash); e != nil {
				t.Fatal(e)
			}
		}
		return task.ID
	}
	a := mk("one", bases[0], true)
	b := mk("one", bases[0], true)
	c := mk("two", bases[1], true)
	d := mk("two", bases[1], false)
	done := make(chan error, 1)
	lease := t.TempDir()
	go func() { done <- s.Work(ctx, lease, 10*time.Second, nil) }()
	defer func() {
		cancel()
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(10 * time.Second):
			t.Error("worker did not stop")
		}
	}()
	state := func(id string) domain.State {
		task, e := db.Get(context.Background(), id)
		if e != nil {
			t.Fatal(e)
		}
		return task.State
	}
	seenParallel := false
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		x, y, z := state(a), state(b), state(c)
		if state(d) != domain.Ready {
			t.Fatal("unapproved task dispatched")
		}
		if x == domain.Running && y == domain.Running {
			t.Fatal("per-project cap broken")
		}
		if (x == domain.Running || y == domain.Running) && z == domain.Running {
			seenParallel = true
		}
		if x == domain.Completed && y == domain.Completed && z == domain.Completed {
			if !seenParallel {
				t.Fatal("no concurrent projects")
			}
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("worker did not complete tasks %s %s %s", state(a), state(b), state(c))
}
