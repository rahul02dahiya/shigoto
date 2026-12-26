// Package tui implements the keyboard-driven draft dashboard.
package tui

import (
	"context"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rahul02dahiya/shigoto/internal/app"
	"github.com/rahul02dahiya/shigoto/internal/domain"
)

type Model struct {
	service       app.Service
	project       int
	view          int
	width, height int
	input, status string
	tasks         []domain.Task
	busy          bool
}
type snapshot struct {
	tasks   []domain.Task
	project string
	err     error
}
type saved struct {
	task domain.Task
	err  error
}

var sections = []string{"Home", "Issues", "Plans", "Agents", "History", "Settings"}
var title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))

func New(s app.Service) Model {
	return Model{service: s, width: 80, height: 24, status: "Draft-only: no agents are started."}
}
func (m Model) active() string {
	if len(m.service.Config.Main.Projects) == 0 {
		return ""
	}
	return m.service.Config.Main.Projects[m.project].ID
}
func (m Model) refresh() tea.Cmd {
	p := m.active()
	s := m.service.Store
	return func() tea.Msg {
		if p == "" {
			return snapshot{project: p}
		}
		rows, err := s.List(context.Background(), p)
		return snapshot{rows, p, err}
	}
}
func (m Model) Init() tea.Cmd { return m.refresh() }
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = v.Width
		m.height = v.Height
	case snapshot:
		if v.project == m.active() {
			if v.err != nil {
				m.status = v.err.Error()
			} else {
				m.tasks = v.tasks
			}
		}
	case saved:
		m.busy = false
		if v.err != nil {
			m.status = v.err.Error()
			return m, nil
		}
		m.status = "Draft saved: " + v.task.ID[:8] + " (not dispatched)"
		m.input = ""
		return m, m.refresh()
	case tea.KeyMsg:
		switch v.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "ctrl+p":
			if m.busy {
				return m, nil
			}
			if n := len(m.service.Config.Main.Projects); n > 0 {
				m.project = (m.project + 1) % n
				m.tasks = nil
				return m, m.refresh()
			}
		case "ctrl+n":
			m.view = (m.view + 1) % len(sections)
		case "ctrl+r":
			return m, m.refresh()
		case "backspace":
			if m.input != "" && !m.busy {
				_, size := utf8.DecodeLastRuneInString(m.input)
				m.input = m.input[:len(m.input)-size]
			}
		case "tab":
			if m.busy {
				return m, nil
			}
			if strings.HasSuffix(m.input, "@agent:") {
				var ids []string
				for _, a := range m.service.Config.Agents {
					if a.Enabled {
						ids = append(ids, a.ID)
					}
				}
				m.status = "Agents: " + strings.Join(ids, ", ")
				if len(ids) == 1 {
					m.input += ids[0] + " "
				}
			} else if strings.HasSuffix(m.input, "@mode:") {
				var ids []string
				for _, mode := range m.service.Config.Modes {
					ids = append(ids, mode.ID)
				}
				m.status = "Modes: " + strings.Join(ids, ", ")
				if len(ids) == 1 {
					m.input += ids[0] + " "
				}
			}
		case "enter":
			if m.busy {
				return m, nil
			}
			trimmed := strings.TrimSpace(m.input)
			if trimmed == "/help" {
				m.status = "@agent:ID @mode:ID instruction · Enter saves a draft; Ctrl+P project"
				m.input = ""
				return m, nil
			}
			if strings.HasPrefix(trimmed, "/") {
				m.status = "Unknown local command. Try /help."
				return m, nil
			}
			if trimmed != "" {
				p, input, s := m.active(), m.input, m.service
				m.busy = true
				m.status = "Saving draft..."
				return m, func() tea.Msg { t, err := s.CreateDraft(context.Background(), p, input); return saved{t, err} }
			}
		default:
			if !m.busy && v.Type == tea.KeyRunes && len(m.input)+len(string(v.Runes)) <= 8192 {
				m.input += string(v.Runes)
			}
			if !m.busy && v.Type == tea.KeySpace && len(m.input) < 8192 {
				m.input += " "
			}
		}
	}
	return m, nil
}
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
func fit(s string, n int) string {
	s = clean(s)
	r := []rune(s)
	if n < 1 {
		return ""
	}
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
func (m Model) View() string {
	w := m.width
	if w < 12 {
		w = 12
	}
	active := m.active()
	if active == "" {
		active = "no project"
	}
	headers := []string{title.Render(fit("SHIGOTO / "+active, w)), fit(strings.Join(sections, " | "), w), fit("View: "+sections[m.view], w)}
	var lines []string
	switch sections[m.view] {
	case "Agents", "Settings":
		for _, a := range m.service.Config.Agents {
			lines = append(lines, fmt.Sprintf("%s [%s] enabled=%t (execution not implemented)", a.ID, a.Adapter, a.Enabled))
		}
		if len(lines) == 0 {
			lines = append(lines, "No agents configured.")
		}
	case "Plans":
		lines = append(lines, "Fixture planning and approval available via CLI; real agent planning pending.")
	case "Issues":
		lines = append(lines, "Assigned GitHub issues available via read-only CLI; local drafts:")
		fallthrough
	default:
		for _, t := range m.tasks {
			lines = append(lines, fmt.Sprintf("%s · %s · %s", t.ID[:8], t.State, t.Instruction))
		}
		if len(m.tasks) == 0 {
			lines = append(lines, "No local tasks yet. Type an instruction below.")
		}
	}
	available := m.height - len(headers) - 4
	if available < 0 {
		available = 0
	}
	if len(lines) > available {
		lines = lines[:available]
	}
	for i := range lines {
		lines[i] = fit(lines[i], w)
	}
	for len(lines) < available {
		lines = append(lines, "")
	}
	body := append(headers, lines...)
	body = append(body, fit(m.status, w), fit("> "+m.input, w), fit("Enter save · Ctrl+P project · Ctrl+N view · Ctrl+C quit", w))
	return strings.Join(body, "\n")
}
