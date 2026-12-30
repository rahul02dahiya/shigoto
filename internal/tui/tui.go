// Package tui implements the keyboard-driven draft dashboard.
package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/rahul02dahiya/shigoto/internal/app"
	"github.com/rahul02dahiya/shigoto/internal/config"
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
	runtime       *runRuntime
	owned         map[string]context.CancelFunc
	runs          map[string]store.Run
	quitting      bool
	polling       bool
	logsTask      string
	logOffset     int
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
type runRuntime struct {
	ctx     context.Context
	cancel  context.CancelFunc
	root    string
	timeout time.Duration
	wg      sync.WaitGroup
}
type runResult struct {
	id  string
	err error
	run store.Run
}
type runTick struct{}
type runSnapshot struct {
	id  string
	run store.Run
	err error
}
type saved struct {
	task domain.Task
	err  error
}

var sections = []string{"Home", "Issues", "Plans", "Agents", "History", "Settings"}
var title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))

func New(s app.Service) Model {
	return NewWithRuntime(context.Background(), s, config.DataDir(), 5*time.Minute)
}

// NewWithRuntime keeps owned subprocesses cancellable independently of TUI rendering.
func NewWithRuntime(parent context.Context, s app.Service, data string, timeout time.Duration) Model {
	ctx, cancel := context.WithCancel(parent)
	return Model{service: s, width: 80, height: 24, status: "Draft tasks; native/offline runs require explicit hash approval.", runtime: &runRuntime{ctx: ctx, cancel: cancel, root: filepath.Join(data, "worktrees"), timeout: timeout}, owned: map[string]context.CancelFunc{}, runs: map[string]store.Run{}}
}

// Close cancels and waits for owned process commands before the caller closes SQLite.
func (m Model) Close() { m.runtime.cancel(); m.runtime.wg.Wait() }
func tickRuns() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return runTick{} })
}
func (m Model) loadRun(id string) tea.Cmd {
	db := m.service.Store
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		r, e := db.GetRun(ctx, id)
		return runSnapshot{id, r, e}
	}
}
func (m Model) startRun(id, hash string) tea.Cmd {
	ctx, cancel := context.WithCancel(m.runtime.ctx)
	m.owned[id] = cancel
	rt, svc := m.runtime, m.service
	ch := make(chan runResult, 1)
	rt.wg.Add(1)
	go func() {
		defer rt.wg.Done()
		defer cancel()
		e := svc.RunProcess(ctx, id, hash, rt.root, rt.timeout)
		rc, c := context.WithTimeout(context.Background(), 2*time.Second)
		defer c()
		r, _ := svc.Store.GetRun(rc, id)
		ch <- runResult{id, e, r}
	}()
	return func() tea.Msg { return <-ch }
}
func (m *Model) cancelOwned() {
	for _, cancel := range m.owned {
		cancel()
	}
}
func (m Model) selectID() string {
	if m.selected >= 0 && m.selected < len(m.tasks) && m.tasks[m.selected].ProjectID == m.active() {
		return m.tasks[m.selected].ID
	}
	return ""
}
func tail(s string) string {
	const limit = 8192
	if len(s) > limit {
		s = s[len(s)-limit:]
		for len(s) > 0 && !utf8.RuneStart(s[0]) {
			s = s[1:]
		}
	}
	return s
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
	case runTick:
		if len(m.owned) == 0 && (m.logsTask == "" || m.runs[m.logsTask].State != "running") {
			m.polling = false
			return m, nil
		}
		cmds := []tea.Cmd{tickRuns(), m.refresh()}
		if m.logsTask != "" {
			cmds = append(cmds, m.loadRun(m.logsTask))
		}
		for id := range m.owned {
			cmds = append(cmds, m.loadRun(id))
		}
		return m, tea.Batch(cmds...)
	case runSnapshot:
		if v.err == nil {
			// A poll may finish after the terminal command result; never regress a terminal record.
			old := m.runs[v.id]
			if old.State == "" || old.State == "running" || v.run.State != "running" {
				m.runs[v.id] = v.run
			}
			if m.logsTask == v.id && v.run.State == "running" && !m.polling {
				m.polling = true
				return m, tickRuns()
			}
		} else if m.logsTask == v.id {
			m.status = "No durable run evidence yet; retry /logs."
		}
		return m, nil
	case runResult:
		delete(m.owned, v.id)
		if v.run.RunID != "" {
			m.runs[v.id] = v.run
		}
		for old := range m.runs {
			if old != v.id && old != m.logsTask {
				if _, ok := m.owned[old]; !ok {
					delete(m.runs, old)
				}
			}
		}
		if v.err != nil {
			m.status = "Run ended: " + v.err.Error()
		} else {
			m.status = "Run completed; no automatic commit or push."
		}
		if m.quitting && len(m.owned) == 0 {
			return m, tea.Quit
		}
		return m, m.refresh()
	case fixtureResult:
		m.busy = false
		if v.err != nil {
			m.status = v.err.Error()
			return m, nil
		}
		if v.project != m.active() {
			return m, m.refresh()
		}
		if v.action == "/plan" || v.action == "/process-plan" {
			m.plan = v.plan
			m.planOffset = 0
			m.view = 2
			if m.plan.Kind == "fixture" {
				m.status = "Review exact fixture plan. /approve then /run-fixture; no real agent."
			} else {
				m.status = "Review process preview. /approve HASH, then /run-process HASH."
			}
		}
		if v.action == "/approve" {
			m.plan.Approved = true
			if m.plan.Kind == "fixture" {
				m.status = "Fixture approved, queued; /run-fixture to complete."
			} else {
				m.status = "Process approved; /run-process HASH to start."
			}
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
			if len(m.owned) > 0 {
				m.quitting = true
				m.cancelOwned()
				m.status = "Cancelling owned runs before exit…"
				return m, nil
			}
			return m, tea.Quit
		case "ctrl+x":
			if cancel, ok := m.owned[m.selectID()]; ok {
				cancel()
				m.status = "Cancelling owned run…"
			} else {
				m.status = "No owned run selected."
			}
			return m, nil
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
				m.logsTask = ""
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
			if m.logsTask != "" && m.view == 4 {
				if m.logOffset > 0 {
					m.logOffset--
				}
				return m, nil
			}
			if m.planOffset > 0 {
				m.planOffset--
			}
		case "ctrl+d":
			if m.logsTask != "" && m.view == 4 {
				if m.logOffset+1 < len(wrappedPlan(tail(m.runs[m.logsTask].Logs), m.width)) {
					m.logOffset++
				}
				return m, nil
			}
			if m.planOffset+1 < len(wrappedPlan(m.plan.Markdown, m.width)) {
				m.planOffset++
			}
		case "ctrl+r":
			if m.logsTask != "" {
				return m, tea.Batch(m.refresh(), m.loadRun(m.logsTask))
			}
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
			if m.busy || m.quitting {
				return m, nil
			}
			trimmed := strings.TrimSpace(m.input)
			if trimmed == "/help" {
				m.status = "Select task; /plan, /process-plan SHA, /approve HASH, /run-process HASH, /logs, /cancel"
				m.input = ""
				return m, nil
			}
			fields := strings.Fields(trimmed)
			action := ""
			if len(fields) > 0 {
				action = fields[0]
			}
			if action == "/cancel" || action == "/logs" {
				id := m.selectID()
				if id == "" {
					m.status = "Select a local task first."
					return m, nil
				}
				m.input = ""
				if action == "/cancel" {
					if cancel, ok := m.owned[id]; ok {
						cancel()
						m.status = "Cancelling owned run…"
					} else {
						m.status = "No owned run selected; cannot cancel another process."
					}
					return m, nil
				}
				m.logsTask = id
				for old := range m.runs {
					if old != id {
						if _, ok := m.owned[old]; !ok {
							delete(m.runs, old)
						}
					}
				}
				m.logOffset = 0
				m.view = 4
				m.status = "Loading durable run evidence…"
				return m, m.loadRun(id)
			}
			if action == "/plan" || action == "/process-plan" || action == "/approve" || action == "/run-fixture" || action == "/run-process" {
				id := m.selectID()
				if id == "" {
					m.status = "Select a local task first."
					return m, nil
				}
				task := m.tasks[m.selected]
				p, preview, svc := m.active(), m.plan, m.service
				if action == "/process-plan" && (len(fields) < 2 || len(fields) > 3 || len(fields) == 3 && fields[2] != "--review") {
					m.status = "Use /process-plan FULL_BASE_SHA [--review]."
					return m, nil
				}
				if action == "/plan" && len(fields) != 1 {
					m.status = "Use /plan to display existing preview."
					return m, nil
				}
				if action != "/plan" && action != "/process-plan" && (m.view != 2 || preview.TaskID != id || preview.Hash == "") {
					m.status = "Review /plan for the selected task before approval."
					return m, nil
				}
				if action == "/approve" || action == "/run-process" || action == "/run-fixture" {
					if preview.Kind == "offline-process" {
						if action == "/run-fixture" || len(fields) != 2 || fields[1] != preview.Hash {
							m.status = "Type the exact displayed process hash; use /approve HASH or /run-process HASH."
							return m, nil
						}
					} else if preview.Kind == "fixture" {
						if action == "/run-process" || len(fields) != 1 {
							m.status = "Fixture uses /approve and /run-fixture."
							return m, nil
						}
					} else {
						m.status = "Unsupported plan kind."
						return m, nil
					}
				}
				if action == "/run-process" || action == "/run-fixture" {
					if !preview.Approved {
						m.status = "Approve the exact plan first."
						return m, nil
					}
				}
				if action == "/run-process" {
					if _, ok := m.owned[id]; ok {
						m.status = "Run already owned by this TUI."
						return m, nil
					}
					first := !m.polling
					m.input = ""
					m.status = "Process dispatch requested; /logs for evidence; Ctrl+X to cancel."
					cmd := m.startRun(id, preview.Hash)
					if first {
						m.polling = true
						return m, tea.Batch(cmd, tickRuns())
					}
					return m, cmd
				}
				m.busy = true
				m.status = "Processing local plan…"
				return m, func() tea.Msg {
					ctx := m.runtime.ctx
					r := fixtureResult{project: p, action: action, plan: preview}
					switch action {
					case "/plan":
						r.plan, r.err = svc.Store.Plan(ctx, id)
						if r.err != nil && task.State == domain.Draft {
							a, ok := svc.Config.Agent(task.Agent)
							if ok && a.Adapter == "fake" {
								r.plan, r.err = svc.FixturePlan(ctx, id)
							} else {
								r.err = fmt.Errorf("Use /process-plan FULL_BASE_SHA for a process agent")
							}
						}
					case "/process-plan":
						r.plan, r.err = svc.ProcessPlan(ctx, id, fields[1], len(fields) == 3)
					case "/approve":
						if preview.Kind == "offline-process" {
							r.err = svc.ApproveProcess(ctx, id, preview.Hash)
						} else {
							r.err = svc.ApproveFixture(ctx, id, preview.Hash)
						}
					case "/run-fixture":
						r.err = svc.RunFixture(ctx, id, preview.Hash)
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
	headers := []string{title.Render(fit("SHIGOTO / "+active, w)), fit(strings.Join(sections, " | "), w), fit(fmt.Sprintf("View: %s · owned runs: %d", sections[m.view], len(m.owned)), w)}
	var lines []string
	switch sections[m.view] {
	case "Agents", "Settings":
		for _, a := range m.service.Config.Agents {
			lines = append(lines, fmt.Sprintf("%s [%s] enabled=%t", a.ID, a.Adapter, a.Enabled))
		}
		if len(lines) == 0 {
			lines = append(lines, "No agents configured.")
		}
	case "Plans":
		if m.plan.TaskID == "" {
			lines = append(lines, "Select a task from Home and use /plan.")
		} else {
			label := "Process plan: "
			if m.plan.Kind == "fixture" {
				label = "Fixture plan: "
			}
			lines = append(lines, label+m.plan.TaskID[:8])
			lines = append(lines, "Hash: "+m.plan.Hash[:32])
			lines = append(lines, "      "+m.plan.Hash[32:])
			planLines := wrappedPlan(m.plan.Markdown, w)
			start := m.planOffset
			if start > len(planLines) {
				start = len(planLines)
			}
			lines = append(lines, planLines[start:]...)
		}
	case "History":
		if m.logsTask != "" {
			r, ok := m.runs[m.logsTask]
			if !ok {
				lines = append(lines, "No durable run evidence available yet.")
			} else {
				lines = append(lines, fmt.Sprintf("Run: %s · state: %s · events: %d", r.RunID, r.State, r.EventCount), "Workspace: "+r.Workspace, "Error: "+r.Error)
				logLines := wrappedPlan(tail(r.Logs), w)
				if m.logOffset < len(logLines) {
					lines = append(lines, logLines[m.logOffset:]...)
				}
			}
			break
		}
		fallthrough
	case "Issues":
		lines = append(lines, "Assigned issues available via read-only CLI; local drafts:")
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
	body = append(body, fit(m.status, w), fit("> "+m.input, w), fit("Enter submit · Ctrl+P project · Ctrl+N view · Ctrl+X cancel · /help", w))
	return strings.Join(body, "\n")
}
