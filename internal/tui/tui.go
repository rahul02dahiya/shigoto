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
	"github.com/rahul02dahiya/shigoto/internal/store"
)

type Model struct {
	service       app.Service
	project       int
	view          int
	width, height int
	input, status string
	tasks         []domain.Task
	busy          bool
	selected      int
	plan          store.Plan
	planOffset    int
}
type snapshot struct {
	tasks   []domain.Task
	project string
	err     error
}
type fixtureResult struct {
	project, action string
	plan            store.Plan
	err             error
}
type saved struct {
	task domain.Task
	err  error
}

var sections = []string{"Home", "Issues", "Plans", "Agents", "History", "Settings"}
var title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))

func New(s app.Service) Model {
	return Model{service: s, width: 80, height: 24, status: "Local draft and fixture mode; no real agents are started."}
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
				selectedID := ""
				if m.selected < len(m.tasks) {
					selectedID = m.tasks[m.selected].ID
				}
				m.tasks = v.tasks
				m.selected = 0
				for i, t := range m.tasks {
					if t.ID == selectedID {
						m.selected = i
						break
					}
				}
				if len(m.tasks) == 0 || m.plan.TaskID != "" && m.plan.TaskID != m.tasks[m.selected].ID {
					m.plan = store.Plan{}
					m.planOffset = 0
				}
			}
		}
	case fixtureResult:
		m.busy = false
		if v.err != nil {
			m.status = v.err.Error()
			return m, nil
		}
		if v.project != m.active() {
			return m, m.refresh()
		}
		if v.action == "/plan" {
			m.plan = v.plan
			m.planOffset = 0
			m.view = 2
			m.status = "Review exact fixture plan. /approve then /run-fixture; no real agent."
		}
		if v.action == "/approve" {
			m.plan.Approved = true
			m.status = "Fixture approved, queued; /run-fixture to complete."
		}
		if v.action == "/run-fixture" {
			m.status = "Synthetic fixture completed; no real agent ran."
		}
		m.input = ""
		return m, m.refresh()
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
				m.selected = 0
				m.plan = store.Plan{}
				m.planOffset = 0
				return m, m.refresh()
			}
		case "ctrl+n":
			m.view = (m.view + 1) % len(sections)
		case "ctrl+up":
			if !m.busy && m.selected > 0 {
				m.selected--
				m.plan = store.Plan{}
				m.planOffset = 0
			}
		case "ctrl+down":
			if !m.busy && m.selected+1 < len(m.tasks) {
				m.selected++
				m.plan = store.Plan{}
				m.planOffset = 0
			}
		case "ctrl+u":
			if m.planOffset > 0 {
				m.planOffset--
			}
		case "ctrl+d":
			if m.planOffset+1 < len(wrappedPlan(m.plan.Markdown, m.width)) {
				m.planOffset++
			}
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
				m.status = "Ctrl+Up/Down selects task; /plan, /approve, /run-fixture"
				m.input = ""
				return m, nil
			}
			if trimmed == "/plan" || trimmed == "/approve" || trimmed == "/run-fixture" {
				if len(m.tasks) == 0 || m.selected >= len(m.tasks) {
					m.status = "Select a local task first."
					return m, nil
				}
				task := m.tasks[m.selected]
				p, preview, s := m.active(), m.plan, m.service
				if task.ProjectID != p {
					m.status = "Selected task is stale; refresh."
					return m, nil
				}
				if trimmed != "/plan" && (m.view != 2 || preview.TaskID != task.ID || preview.Hash == "") {
					m.status = "Review /plan for the selected task before approval."
					return m, nil
				}
				if trimmed != "/plan" && preview.Kind != "fixture" {
					m.status = "Offline process approvals/dispatch require explicit CLI commands."
					return m, nil
				}
				if trimmed == "/run-fixture" && !preview.Approved {
					m.status = "Approve the fixture plan first."
					return m, nil
				}
				m.busy = true
				m.status = "Processing local fixture..."
				return m, func() tea.Msg {
					ctx := context.Background()
					r := fixtureResult{project: p, action: trimmed, plan: preview}
					switch trimmed {
					case "/plan":
						r.plan, r.err = s.Store.Plan(ctx, task.ID)
						if r.err != nil && task.State == domain.Draft {
							r.plan, r.err = s.FixturePlan(ctx, task.ID)
						}
					case "/approve":
						r.err = s.ApproveFixture(ctx, task.ID, preview.Hash)
					case "/run-fixture":
						r.err = s.RunFixture(ctx, task.ID, preview.Hash)
					}
					return r
				}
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
func wrappedPlan(markdown string, width int) []string {
	if width < 12 {
		width = 12
	}
	var result []string
	for _, line := range strings.Split(markdown, "\n") {
		runes := []rune(clean(line))
		for len(runes) > width {
			result = append(result, string(runes[:width]))
			runes = runes[width:]
		}
		result = append(result, string(runes))
	}
	return result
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
		if m.plan.TaskID == "" {
			lines = append(lines, "Select a task from Home and use /plan.")
		} else {
			lines = append(lines, "Fixture plan: "+m.plan.TaskID[:8])
			lines = append(lines, "Hash: "+m.plan.Hash[:32])
			lines = append(lines, "      "+m.plan.Hash[32:])
			planLines := wrappedPlan(m.plan.Markdown, w)
			start := m.planOffset
			if start > len(planLines) {
				start = len(planLines)
			}
			lines = append(lines, planLines[start:]...)
		}
	case "Issues":
		lines = append(lines, "Assigned GitHub issues available via read-only CLI; local drafts:")
		fallthrough
	default:
		for i, t := range m.tasks {
			prefix := "  "
			if i == m.selected {
				prefix = "> "
			}
			suffix := ""
			if t.GitState == "uncommitted" {
				suffix += " · uncommitted"
			}
			if t.GitState == "committed" {
				suffix += " · committed locally"
			}
			if t.ReviewState == "accepted" {
				suffix += " · reviewed"
			}
			if t.ReviewState == "changes_requested" {
				suffix += " · changes requested"
			}
			if t.ReviewState == "pending" {
				suffix += " · review pending"
			}
			lines = append(lines, fmt.Sprintf("%s%s · %s%s · %s", prefix, t.ID[:8], t.State, suffix, t.Instruction))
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
		if (sections[m.view] == "Home" || sections[m.view] == "History") && m.selected >= available && available > 0 {
			start := m.selected - available + 1
			if start+available <= len(lines) {
				lines = lines[start : start+available]
			} else {
				lines = lines[:available]
			}
		} else {
			lines = lines[:available]
		}
	}
	for i := range lines {
		lines[i] = fit(lines[i], w)
	}
	for len(lines) < available {
		lines = append(lines, "")
	}
	body := append(headers, lines...)
	body = append(body, fit(m.status, w), fit("> "+m.input, w), fit("Enter submit · Ctrl+P project · Ctrl+N view · /help · Ctrl+C quit", w))
	return strings.Join(body, "\n")
}
