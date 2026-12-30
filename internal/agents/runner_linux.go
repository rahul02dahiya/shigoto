//go:build linux

package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const maxRequest = 128 * 1024
const maxLog = 16 * 1024

type Result struct {
	ExitCode      int
	Terminal      string
	EventCount    int
	Logs          string
	ReviewVerdict string
}

type capBuffer struct{ b bytes.Buffer }

func (c *capBuffer) Write(p []byte) (int, error) {
	n := len(p)
	left := maxLog - c.b.Len()
	if left > 0 {
		if len(p) > left {
			p = p[:left]
		}
		_, _ = c.b.Write(p)
	}
	return n, nil
}
func (c *capBuffer) add(s string) { _, _ = io.WriteString(c, s) }

// VerifySandbox declines live execution unless Ubuntu's installed bubblewrap
// binary is root-owned and not writable by non-root users.
func VerifySandbox() (string, error) {
	p, err := filepath.EvalSymlinks("/usr/bin/bwrap")
	if err != nil {
		return "", errors.New("offline process execution requires Ubuntu bubblewrap (/usr/bin/bwrap)")
	}
	info, err := os.Stat(p)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 || info.Mode().Perm()&0111 == 0 {
		return "", errors.New("unsafe bubblewrap binary")
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Uid != 0 {
		return "", errors.New("bubblewrap binary must be root-owned")
	}
	return p, nil
}

// RunOffline exposes only the isolated worktree and the explicitly registered
// executable. No host home, credentials, provider network or writable host
// system paths are available. A failed bubblewrap launch is never retried
// outside the sandbox.
func RunOffline(ctx context.Context, request Request, worktree, wrapper string, args []string, writes bool, timeout time.Duration) (Result, error) {
	empty := Result{ExitCode: -1}
	launcher, err := VerifySandbox()
	if err != nil {
		return empty, err
	}
	if !filepath.IsAbs(worktree) || !filepath.IsAbs(wrapper) {
		return empty, errors.New("absolute workspace and wrapper paths required")
	}
	canonical, err := filepath.EvalSymlinks(worktree)
	if err != nil || canonical != worktree {
		return empty, errors.New("workspace is not canonical")
	}
	info, err := os.Stat(worktree)
	if err != nil || !info.IsDir() {
		return empty, errors.New("invalid worktree")
	}
	executable, err := filepath.EvalSymlinks(wrapper)
	if err != nil {
		return empty, err
	}
	info, err = os.Stat(executable)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || info.Mode().Perm()&0022 != 0 {
		return empty, errors.New("wrapper must be a regular executable not writable by group or others")
	}
	// Mount only system runtimes. proc/dev are new namespaces, no host /home
	// or /run mount, network isolated via --unshare-all.
	argv := []string{"--unshare-all", "--cap-drop", "ALL", "--die-with-parent", "--new-session", "--clearenv", "--ro-bind", "/usr", "/usr", "--proc", "/proc", "--dev", "/dev", "--tmpfs", "/tmp", "--dir", "/home", "--dir", "/home/shigoto", "--dir", "/etc", "--setenv", "HOME", "/home/shigoto", "--setenv", "PATH", "/usr/bin:/bin", "--setenv", "LANG", "C", "--setenv", "PYTHONDONTWRITEBYTECODE", "1"}
	for _, p := range []string{"/bin", "/lib", "/lib64"} {
		if stat, e := os.Lstat(p); e == nil {
			if stat.Mode()&os.ModeSymlink != 0 {
				target, e := os.Readlink(p)
				if e != nil {
					return empty, e
				}
				argv = append(argv, "--symlink", target, p)
			} else {
				argv = append(argv, "--ro-bind", p, p)
			}
		}
	}
	if _, e := os.Stat("/etc/ld.so.cache"); e == nil {
		argv = append(argv, "--ro-bind", "/etc/ld.so.cache", "/etc/ld.so.cache")
	}
	option := "--ro-bind"
	request.AllowedTools = []string{"read"}
	if writes {
		option = "--bind"
		request.AllowedTools = []string{"read", "write_workspace"}
	}
	request.Workspace = "/workspace"
	// Protect the .git indirection file from wrapper modifications and hide
	// its host path. The worktree's actual Git metadata stays unmounted.
	gitFile := filepath.Join(worktree, ".git")
	stat, e := os.Lstat(gitFile)
	if e != nil || !stat.Mode().IsRegular() {
		return empty, errors.New("expected retained Git worktree metadata")
	}
	argv = append(argv, option, worktree, "/workspace", "--ro-bind", "/dev/null", "/workspace/.git", "--ro-bind", executable, "/shigoto-adapter", "--chdir", "/workspace", "--", "/shigoto-adapter")
	argv = append(argv, args...)
	return runCommand(ctx, launcher, argv, nil, request, timeout)
}

// runCommand is intentionally unexported: only RunOffline may expose real
// execution. Tests invoke an in-package synthetic subprocess fixture.
func runCommand(parent context.Context, executable string, args, env []string, request Request, timeout time.Duration) (Result, error) {
	result := Result{ExitCode: -1}
	if timeout <= 0 || timeout > 30*time.Minute || request.SchemaVersion != 1 || request.RunID == "" {
		return result, errors.New("invalid process request or timeout")
	}
	data, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	if len(data) > maxRequest {
		return result, errors.New("request too large")
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	if err = ctx.Err(); err != nil {
		return result, err
	}
	cmd := exec.Command(executable, args...)
	cmd.Env = append([]string{"PATH=/usr/bin:/bin", "LANG=C"}, env...)
	cmd.Stdin = bytes.NewReader(append(data, '\n'))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return result, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return result, err
	}
	if err = cmd.Start(); err != nil {
		return result, err
	}
	type parseResult struct {
		events   int
		terminal string
		verdict  string
		log      string
		err      error
	}
	parsed := make(chan parseResult, 1)
	errlog := make(chan string, 1)
	go func() {
		var p parseResult
		var logs capBuffer
		reporter := progressFor(parent)
		firstLog := true
		reporter.report(Progress{Logs: "Offline adapter started; waiting for validated events."}, true)
		p.err = Parse(stdout, request.RunID, func(e Event) error {
			p.events++
			if e.Type == "completed" || e.Type == "failed" {
				p.terminal = e.Type
				if e.Type == "completed" && request.Review != nil {
					var verdict struct {
						ReviewVerdict string `json:"reviewVerdict"`
					}
					if json.Unmarshal(e.Payload, &verdict) == nil && (verdict.ReviewVerdict == "approve" || verdict.ReviewVerdict == "changes_requested") {
						p.verdict = verdict.ReviewVerdict
					}
				}
			}
			if e.Type == "log" || e.Type == "progress" {
				var v struct {
					Text string `json:"text"`
				}
				if json.Unmarshal(e.Payload, &v) == nil {
					logs.add(SafeLog(v.Text, nil) + "\n")
				}
			}
			hasLog := logs.b.Len() > 0
			reporter.report(Progress{EventCount: p.events, Logs: SafeLog(logs.b.String(), nil)}, p.events == 1 || firstLog && hasLog)
			if hasLog {
				firstLog = false
			}
			return nil
		})
		_, _ = io.Copy(io.Discard, stdout)
		p.log = logs.b.String()
		parsed <- p
	}()
	go func() { var b capBuffer; _, _ = io.Copy(&b, stderr); errlog <- SafeLog(b.b.String(), nil) }()
	type outcome struct {
		p      parseResult
		stderr string
		wait   error
	}
	done := make(chan outcome, 1)
	go func() { p := <-parsed; e := <-errlog; done <- outcome{p, e, cmd.Wait()} }()
	var o outcome
	var contextErr error
	select {
	case o = <-done:
	case <-ctx.Done():
		contextErr = ctx.Err()
		// Only this newly started process group is signalled. Never use a PID
		// restored from durable state. Escalate after a bounded grace period.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		timer := time.NewTimer(2 * time.Second)
		select {
		case o = <-done:
			timer.Stop()
		case <-timer.C:
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			// Close pipes in case a descendant retained them; process group kill
			// still happens first, then Wait reaps the owned leader.
			_ = stdout.Close()
			_ = stderr.Close()
			o = <-done
		}
	}
	result.EventCount = o.p.events
	result.Terminal = o.p.terminal
	result.ReviewVerdict = o.p.verdict
	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}
	var logs capBuffer
	logs.add(o.p.log)
	if o.stderr != "" {
		logs.add("[stderr]\n" + o.stderr)
	}
	result.Logs = SafeLog(logs.b.String(), nil)
	if contextErr != nil {
		return result, contextErr
	}
	if o.wait != nil {
		return result, fmt.Errorf("adapter process failed (exit %d)", result.ExitCode)
	}
	if o.p.err != nil {
		return result, o.p.err
	}
	if result.Terminal != "completed" || result.ExitCode != 0 {
		return result, errors.New("adapter did not report successful terminal event")
	}
	return result, nil
}

// Prevent accidentally passing undeclared credential environment through
// the offline runner: no environment names are permitted in this mode.
func OfflineEnvAllowed(names []string) bool { return len(names) == 0 }
func CleanArgs(args []string) bool {
	for _, a := range args {
		if strings.ContainsRune(a, 0) || len(a) > 4096 {
			return false
		}
	}
	return len(args) <= 64
}
