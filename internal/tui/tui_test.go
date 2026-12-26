package tui

import (
	"context"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rahul02dahiya/shigoto/internal/app"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
	"path/filepath"
	"strings"
	"testing"
)

func TestComposerVisible(t *testing.T) {
	m := New(app.Service{Config: config.Config{Main: config.Main{Projects: []config.Project{{ID: "a"}, {ID: "b"}}}}})
	for _, w := range []int{60, 80, 120} {
		mm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: 24})
		m = mm.(Model)
		for i := 0; i < len(sections); i++ {
			if !strings.Contains(m.View(), "> ") {
				t.Fatalf("composer missing from %s width=%d", sections[m.view], w)
			}
			mm, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlN})
			m = mm.(Model)
		}
	}
	mm, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	m = mm.(Model)
	if m.active() != "b" {
		t.Fatalf("project %q", m.active())
	}
}

func TestFixtureCommandsRequirePreview(t *testing.T) {
	m := New(app.Service{})
	m.input = "/approve"
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("approval without task dispatched")
	}
	if !strings.Contains(next.(Model).status, "Select a local task") {
		t.Fatal(next.(Model).status)
	}
}

func TestFixturePreviewApproveAndRun(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := app.Service{Store: db, Config: config.Config{Main: config.Main{Projects: []config.Project{{ID: "demo", Root: t.TempDir(), Source: "local"}}}, Agents: []config.Agent{{ID: "fake", Adapter: "fake", Enabled: true, SupportedModes: []string{"plan"}}}, Modes: []config.Mode{{ID: "plan"}}}}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	m := New(s)
	send := func(msg tea.Msg) {
		var cmd tea.Cmd
		for {
			next, c := m.Update(msg)
			m = next.(Model)
			cmd = c
			if cmd == nil {
				break
			}
			msg = cmd()
		}
	}
	send(m.Init()())
	m.input = "@agent:fake @mode:plan Inspect"
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.tasks) != 1 {
		t.Fatal("draft missing")
	}
	m.input = "/plan"
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if m.plan.Hash == "" || m.view != 2 || !strings.Contains(m.View(), "Fixture plan") {
		t.Fatal("preview missing")
	}
	m.input = "/approve"
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.plan.Approved || m.tasks[0].State != domain.Queued {
		t.Fatal("approval missing")
	}
	m.input = "/run-fixture"
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if m.tasks[0].State != domain.Completed {
		t.Fatalf("status=%s", m.status)
	}
}
