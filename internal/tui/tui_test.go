package tui

import (
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rahul02dahiya/shigoto/internal/app"
	"github.com/rahul02dahiya/shigoto/internal/config"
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
