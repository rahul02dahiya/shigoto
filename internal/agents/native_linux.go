//go:build linux

package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/config"
)

// NativeCLI uses the selected provider's documented permission policy. It is
// opt-in, networked, and not equivalent to the offline bubblewrap boundary.
func NativeArgs(a config.Agent, writes bool) ([]string, error) {
	if !a.NativeTrust || a.Adapter != "native-cli-v1" || len(a.Args) != 0 || len(a.EnvAllow) != 0 {
		return nil, errors.New("native trust required; arbitrary flags/variables refused")
	}
	if a.AuthMode != "session" && a.AuthMode != "api_key" {
		return nil, errors.New("invalid native auth mode")
	}
	if strings.HasPrefix(a.Model, "-") || strings.ContainsAny(a.Model, "\x00\r\n") || len(a.Model) > 128 {
		return nil, errors.New("invalid model")
	}
	var args []string
	switch a.Provider {
	case "codex":
		mode := "read-only"
		if writes {
			mode = "workspace-write"
		}
		args = []string{"exec", "--json", "--ephemeral", "--sandbox", mode, "-c", "approval_policy=\"never\"", "-c", "sandbox_workspace_write.network_access=false"}
	case "claude":
		mode, tools := "plan", "Read,Glob,Grep"
		if writes {
			mode, tools = "acceptEdits", "Read,Glob,Grep,Edit,Write"
		}
		args = []string{"--print", "--output-format", "json", "--permission-mode", mode, "--tools", tools, "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`, "--no-session-persistence"}
	case "agy":
		mode, modelProvider := "plan", ""
		if writes {
			mode = "accept-edits"
		}
		if a.AuthMode == "api_key" {
			modelProvider = "gemini"
		}
		settings := `{"toolPermission":"request-review","modelProvider":"` + modelProvider + `"}`
		args = []string{"--no-server", "--input-format", "stream-json", "--output-format", "stream-json", "--mode", mode, "--sandbox", "--disable-slash-commands", "--settings", settings}
	case "gemini":
		mode := "plan"
		if writes {
			mode = "auto_edit"
		}
		args = []string{"--output-format", "json", "--sandbox", "--approval-mode", mode}
	default:
		return nil, errors.New("unknown native provider")
	}
	if a.Model != "" {
		args = append(args, "--model", a.Model)
	}
	if a.Provider == "codex" {
		args = append(args, "-")
	}
	// Claude and Gemini read piped stdin as the prompt; no shell or command-line
	// interpolation of the user's instruction.
	return args, nil
}
func nativeEnv(a config.Agent) ([]string, []string, error) {
	var env, secret []string
	for _, key := range []string{"HOME", "PATH", "LANG", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	if a.AuthMode == "session" {
		return env, nil, nil
	}
	var key string
	switch a.Provider {
	case "codex":
		key = "CODEX_API_KEY"
	case "claude":
		key = "ANTHROPIC_API_KEY"
	case "gemini", "agy":
		key = "GEMINI_API_KEY"
	default:
		return nil, nil, errors.New("unknown provider")
	}
	value, ok := os.LookupEnv(key)
	if a.Provider == "codex" && (!ok || strings.TrimSpace(value) == "") {
		value, ok = os.LookupEnv("OPENAI_API_KEY")
	}
	if !ok || strings.TrimSpace(value) == "" {
		if a.Provider == "codex" {
			return nil, nil, errors.New("set CODEX_API_KEY or OPENAI_API_KEY in your shell")
		}
		return nil, nil, fmt.Errorf("set %s in your shell", key)
	}
	env = append(env, key+"="+value)
	secret = append(secret, value)
	return env, secret, nil
}

type outputLimit struct {
	buf      bytes.Buffer
	overflow bool
}

func (o *outputLimit) Write(p []byte) (int, error) {
	n := len(p)
	remaining := 2*1024*1024 - o.buf.Len()
	if len(p) > remaining {
		o.overflow = true
		p = p[:remaining]
	}
	_, _ = o.buf.Write(p)
	return n, nil
}
func parseNative(provider string, data []byte) (string, error) {
	switch provider {
	case "codex":
		completed := false
		var messages []string
		for _, line := range bytes.Split(data, []byte("\n")) {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			var row struct {
				Type string                      `json:"type"`
				Item struct{ Type, Text string } `json:"item"`
			}
			if json.Unmarshal(line, &row) != nil {
				return "", errors.New("invalid Codex event")
			}
			if row.Type == "turn.failed" || row.Type == "error" {
				return "", errors.New("Codex reported failure")
			}
			if row.Type == "turn.completed" {
				completed = true
			}
			if row.Type == "item.completed" && row.Item.Type == "agent_message" {
				messages = append(messages, row.Item.Text)
			}
		}
		if !completed {
			return "", errors.New("Codex completion event missing")
		}
		return strings.Join(messages, "\n"), nil
	case "claude":
		var row struct {
			Type    string `json:"type"`
			Subtype string `json:"subtype"`
			Result  string `json:"result"`
			IsError bool   `json:"is_error"`
		}
		if json.Unmarshal(data, &row) != nil || row.Type != "result" || row.Subtype != "success" || row.IsError {
			return "", errors.New("Claude did not report successful result")
		}
		return row.Result, nil
	case "agy":
		return parseAGY(data, "")
	case "gemini":
		var row struct {
			Response *string         `json:"response"`
			Error    json.RawMessage `json:"error"`
		}
		if json.Unmarshal(data, &row) != nil || row.Response == nil || (len(row.Error) > 0 && string(row.Error) != "null") {
			return "", errors.New("Gemini did not report successful response")
		}
		return *row.Response, nil
	}
	return "", errors.New("unknown provider")
}
func parseAGY(data []byte, expectedCwd string) (string, error) {
	initialized, completed := false, false
	var answer string
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row struct {
			Event string `json:"event"`
			Init  struct {
				Cwd            string `json:"cwd"`
				PermissionMode string `json:"permission_mode"`
			} `json:"init"`
			Step struct {
				ToolInfo struct {
					Error json.RawMessage `json:"error"`
				} `json:"tool_info"`
			} `json:"step_update"`
			Result struct {
				Status   string  `json:"status"`
				Response *string `json:"response"`
				Error    string  `json:"error"`
				NumTurns int     `json:"num_turns"`
			} `json:"result"`
		}
		if completed || json.Unmarshal(line, &row) != nil {
			return "", errors.New("invalid Antigravity event sequence")
		}
		switch row.Event {
		case "init":
			if initialized || row.Init.PermissionMode != "request-review" || !filepath.IsAbs(row.Init.Cwd) || (expectedCwd != "" && filepath.Clean(row.Init.Cwd) != filepath.Clean(expectedCwd)) {
				return "", errors.New("Antigravity permission or workspace mismatch")
			}
			initialized = true
		case "step_update":
			if !initialized || (len(row.Step.ToolInfo.Error) > 0 && string(row.Step.ToolInfo.Error) != "null") {
				return "", errors.New("Antigravity tool or event failure")
			}
		case "result":
			if !initialized || row.Result.Status != "SUCCESS" || row.Result.NumTurns != 1 || row.Result.Response == nil || row.Result.Error != "" {
				return "", errors.New("Antigravity did not report successful single-turn completion")
			}
			answer, completed = *row.Result.Response, true
		default:
			return "", errors.New("unknown Antigravity event")
		}
	}
	if !completed {
		return "", errors.New("Antigravity completion event missing")
	}
	return answer, nil
}

func RunNative(parent context.Context, a config.Agent, executable, worktree, prompt string, writes bool, timeout time.Duration) (Result, error) {
	return runNative(parent, a, executable, worktree, prompt, writes, timeout, nil)
}

// RunNativeReview parses the raw final answer before log sanitization can
// change its meaning. No free-form provider response is returned or stored.
func RunNativeReview(parent context.Context, a config.Agent, executable, worktree, prompt string, timeout time.Duration, verdict func(string) (string, error)) (Result, error) {
	if verdict == nil {
		return Result{ExitCode: -1}, errors.New("native review verdict parser required")
	}
	return runNative(parent, a, executable, worktree, prompt, false, timeout, verdict)
}

// nativeProgressWriter observes only newline counts from documented streaming
// formats. It never sends output bytes or stderr to the progress callback.
type nativeProgressWriter struct {
	output    *outputLimit
	reporter  progressReporter
	streaming bool
	lines     int
	partial   bool
}

func (w *nativeProgressWriter) Write(p []byte) (int, error) {
	n, e := w.output.Write(p)
	if w.streaming && !w.output.overflow {
		before := w.lines
		for _, b := range p {
			if b == '\n' {
				if w.partial {
					w.lines++
				}
				w.partial = false
			} else if b != '\r' && b != ' ' && b != '\t' {
				w.partial = true
			}
		}
		w.reporter.report(Progress{EventCount: w.lines, Logs: "Native provider running; output record counts are observational, not verified completion."}, before == 0 && w.lines > 0)
	}
	return n, e
}

func runNative(parent context.Context, a config.Agent, executable, worktree, prompt string, writes bool, timeout time.Duration, verdict func(string) (string, error)) (Result, error) {
	result := Result{ExitCode: -1}
	args, err := NativeArgs(a, writes)
	if err != nil {
		return result, err
	}
	if !filepath.IsAbs(executable) || !filepath.IsAbs(worktree) || timeout <= 0 || timeout > 30*time.Minute {
		return result, errors.New("invalid native execution scope")
	}
	env, secrets, err := nativeEnv(a)
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = worktree
	cmd.Env = env
	cmd.Stdin = strings.NewReader(prompt)
	if a.Provider == "agy" {
		encoded, err := json.Marshal(map[string]any{"event": "user", "message": map[string]string{"content": prompt}})
		if err != nil {
			return result, err
		}
		cmd.Stdin = bytes.NewReader(append(encoded, '\n'))
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	var stdout, stderr outputLimit
	progress := &nativeProgressWriter{output: &stdout, reporter: progressFor(parent), streaming: a.Provider == "codex" || a.Provider == "agy"}
	progress.reporter.report(Progress{Logs: "Native provider starting; raw output is not retained as live evidence."}, true)
	cmd.Stdout = progress
	if a.Provider == "agy" {
		cmd.Stderr = &stderr
	}
	// Do not retain raw native stderr or events: these can include authentication
	// diagnostics and tool payloads. Only the structured final response is kept.
	err = cmd.Run()
	result.EventCount = progress.lines
	if progress.streaming && progress.partial && !stdout.overflow {
		result.EventCount++
	}
	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if err != nil {
		return result, fmt.Errorf("native CLI failed (exit %d); check provider login, quota and permissions locally", result.ExitCode)
	}
	if stdout.overflow {
		return result, errors.New("native response exceeds output limit")
	}
	if a.Provider == "agy" && (stderr.overflow || len(bytes.TrimSpace(stderr.buf.Bytes())) > 0) {
		return result, errors.New("Antigravity emitted diagnostics; permissions or execution may be incomplete")
	}
	answer, err := parseNative(a.Provider, stdout.buf.Bytes())
	if a.Provider == "agy" {
		answer, err = parseAGY(stdout.buf.Bytes(), worktree)
	}
	if err != nil {
		return result, err
	}
	if verdict != nil {
		result.ReviewVerdict, err = verdict(answer)
		if err != nil {
			return result, err
		}
	} else {
		result.Logs = SafeLog(answer, secrets)
	}
	result.Terminal = "completed"
	return result, nil
}
