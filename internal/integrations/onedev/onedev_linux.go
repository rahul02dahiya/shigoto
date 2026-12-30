//go:build linux

// Package onedev runs an explicitly trusted local read-only issue-list bridge.
// It does not implement OneDev authentication or mutate remote issues.
package onedev

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const maxOutput = 1024 * 1024
const timeout = 15 * time.Second

type Issue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	State  string `json:"state"`
	URL    string `json:"html_url"`
}

type Client struct {
	command string
	timeout time.Duration
}

var projectPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)

func ValidProject(repo string) bool {
	if len(repo) > 256 || !projectPattern.MatchString(repo) {
		return false
	}
	for _, part := range strings.Split(repo, "/") {
		if part == "." || part == ".." || strings.HasPrefix(part, "-") {
			return false
		}
	}
	return true
}

// New requires local user trust, not merely a command discovered on PATH.
func New(command string, trusted bool) (*Client, error) {
	if !trusted || !filepath.IsAbs(command) {
		return nil, errors.New("OneDev requires an explicitly trusted absolute tod bridge command")
	}
	canonical, err := filepath.EvalSymlinks(command)
	if err != nil {
		return nil, errors.New("OneDev bridge executable unavailable")
	}
	info, err := os.Stat(canonical)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || info.Mode().Perm()&0022 != 0 {
		return nil, errors.New("OneDev bridge must be a regular executable not writable by group or others")
	}
	return &Client{command: canonical, timeout: timeout}, nil
}

type boundedOutput struct {
	bytes.Buffer
	overflow bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > maxOutput-b.Len() {
		b.overflow = true
		return 0, errors.New("OneDev issue response exceeds size limit")
	}
	return b.Buffer.Write(p)
}

// Assigned invokes one fixed, read-only argv contract. A locally verified
// wrapper around tod may adapt this contract to the installed CLI's version.
// The request never executes a shell and cannot choose a different operation.
func (c *Client) Assigned(parent context.Context, repo string, page int) ([]Issue, error) {
	if !ValidProject(repo) || page < 1 || page > 100 {
		return nil, errors.New("invalid OneDev project or page")
	}
	// Revalidate executable permissions before each dispatch.
	checked, err := New(c.command, true)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, checked.command, "issues", "--project", repo, "--page", strconv.Itoa(page), "--format", "json")
	cmd.Dir = "/"
	// Local login/config discovery only. Never copy arbitrary provider secrets.
	for _, key := range []string{"HOME", "PATH", "LANG", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_RUNTIME_DIR", "DBUS_SESSION_BUS_ADDRESS", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	var stdout boundedOutput
	cmd.Stdout = &stdout
	// Do not retain or display raw stderr: it may contain credential diagnostics.
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if stdout.overflow {
		return nil, errors.New("OneDev issue response exceeds size limit")
	}
	if err != nil {
		return nil, errors.New("OneDev issue listing failed; check the local bridge and login")
	}
	var rows []Issue
	trimmed := bytes.TrimSpace(stdout.Bytes())
	if len(trimmed) == 0 || trimmed[0] != '[' || json.Unmarshal(trimmed, &rows) != nil || len(rows) > 50 {
		return nil, errors.New("invalid OneDev issue list: expected JSON array of at most 50 issues")
	}
	seen := make(map[int]bool)
	for _, row := range rows {
		if row.Number <= 0 || seen[row.Number] || strings.TrimSpace(row.Title) == "" || row.State != "open" || len(row.Title) > 4096 || len(row.URL) > 4096 {
			return nil, fmt.Errorf("invalid OneDev issue metadata")
		}
		seen[row.Number] = true
	}
	return rows, nil
}
