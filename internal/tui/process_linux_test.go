//go:build linux

package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/rahul02dahiya/shigoto/internal/app"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

func TestTUIProcessDispatchAndCancel(t *testing.T) {
	for _, cancelRun := range []bool{false, true} {
		name := "completed"
		if cancelRun {
			name = "cancelled"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			root := t.TempDir()
			git := func(args ...string) string {
				t.Helper()
				b, err := exec.Command("/usr/bin/git", append([]string{"-C", root}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("git: %s: %v", b, err)
				}
				return strings.TrimSpace(string(b))
			}
			git("init", "-b", "main")
			git("config", "user.name", "fixture")
			git("config", "user.email", "fixture@example.invalid")
			git("commit", "--allow-empty", "-m", "fixture")
			base := git("rev-parse", "HEAD")
			path := filepath.Join(t.TempDir(), "fake-codex")
			script := "#!/bin/sh\ncat >/dev/null\nprintf fixture > started\n"
			if cancelRun {
				script += "printf '%s\\n' '{\"type\":\"tool.started\",\"private\":\"SYNTHETIC_PRIVATE_VALUE\"}'\nsleep 20\n"
			}
			script += "printf '%s\\n' '{\"type\":\"item.completed\",\"item\":{\"type\":\"agent_message\",\"text\":\"fixture done\"}}' '{\"type\":\"turn.completed\"}'\n"
			if e := os.WriteFile(path, []byte(script), 0700); e != nil {
				t.Fatal(e)
			}
			db, e := store.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			svc := app.Service{Store: db, Config: config.Config{Main: config.Main{MaxParallel: 1, MaxPerProject: 1, Projects: []config.Project{{ID: "demo", Root: root, Source: "local"}}}, Agents: []config.Agent{{ID: "native", Adapter: "native-cli-v1", Provider: "codex", AuthMode: "session", NativeTrust: true, Enabled: true, Command: path, SupportedModes: []string{"code"}}}, Modes: []config.Mode{{ID: "code", WritesWorkspace: true, RequiresApproval: true}}}}
			if e = svc.RegisterProjects(ctx); e != nil {
				t.Fatal(e)
			}
			m := NewWithRuntime(ctx, svc, t.TempDir(), 25*time.Second)
			defer m.Close()
			step := func(msg tea.Msg) tea.Cmd { next, cmd := m.Update(msg); m = next.(Model); return cmd }
			settle := func(cmd tea.Cmd) {
				for cmd != nil {
					cmd = step(cmd())
				}
			}
			submit := func(input string) tea.Cmd { m.input = input; return step(tea.KeyMsg{Type: tea.KeyEnter}) }
			settle(m.Init())
			settle(submit("@agent:native @mode:code synthetic task"))
			if len(m.tasks) != 1 {
				t.Fatal("missing task")
			}
			settle(submit("/process-plan " + base))
			hash := m.plan.Hash
			if hash == "" || m.plan.BaseSHA != base || !strings.Contains(m.View(), "Process plan") {
				t.Fatal(m.status)
			}
			if cmd := submit("/run-process " + hash); cmd != nil {
				t.Fatal("unapproved execution dispatched")
			}
			if cmd := submit("/approve wrong"); cmd != nil {
				t.Fatal("wrong hash approved")
			}
			settle(submit("/approve " + hash))
			if !m.plan.Approved {
				t.Fatal(m.status)
			}
			cmd := submit("/run-process " + hash)
			if cmd == nil || len(m.owned) != 1 || m.busy {
				t.Fatal("run did not dispatch asynchronously")
			}
			batch, ok := cmd().(tea.BatchMsg)
			if !ok || len(batch) != 2 {
				t.Fatalf("expected run and polling commands")
			}
			id := m.tasks[0].ID
			if cancelRun {
				deadline := time.Now().Add(8 * time.Second)
				for {
					r, _ := db.GetRun(ctx, id)
					if r.Workspace != "" && r.EventCount == 1 && strings.Contains(r.Logs, "Native provider running") {
						if _, e = os.Stat(filepath.Join(r.Workspace, "started")); e == nil {
							break
						}
					}
					if time.Now().After(deadline) {
						t.Fatal("fake CLI live evidence never recorded")
					}
					time.Sleep(25 * time.Millisecond)
				}
				settle(submit("/logs"))
				if view := m.View(); !strings.Contains(view, "events: 1") || strings.Contains(view, "SYNTHETIC_PRIVATE_VALUE") {
					t.Fatal(view)
				}
				if cmd := step(tea.KeyMsg{Type: tea.KeyCtrlC}); cmd != nil || !m.quitting {
					t.Fatal("quit should await cancellation")
				}
			}
			result := make(chan tea.Msg, 1)
			go func() { result <- batch[0]() }()
			var msg tea.Msg
			select {
			case msg = <-result:
			case <-time.After(8 * time.Second):
				t.Fatal("owned subprocess did not finish")
			}
			next := step(msg)
			if !cancelRun {
				settle(next)
			} else {
				if next == nil {
					t.Fatal("cancelled run did not finish quit")
				}
			}
			task, e := db.Get(ctx, id)
			if e != nil {
				t.Fatal(e)
			}
			expected := domain.Completed
			if cancelRun {
				expected = domain.Cancelled
			}
			if task.State != expected {
				t.Fatalf("expected %s got %s (%s)", expected, task.State, m.status)
			}
			if len(m.owned) != 0 {
				t.Fatal("run ownership leaked")
			}
			if git("rev-parse", "HEAD") != base {
				t.Fatal("original branch advanced")
			}
			if _, e = os.Stat(filepath.Join(root, "started")); !os.IsNotExist(e) {
				t.Fatal("original checkout changed")
			}
			if !cancelRun {
				settle(submit("/logs"))
				if !strings.Contains(m.View(), "fixture done") {
					t.Fatal(m.View())
				}
			}
		})
	}
}

func TestRunLogTailBounded(t *testing.T) {
	got := tail(strings.Repeat("€", 5000))
	if len(got) > 8192 || strings.ContainsRune(got, '�') {
		t.Fatal("invalid bounded tail")
	}
}
