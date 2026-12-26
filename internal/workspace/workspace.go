// Package workspace creates isolated, retained Git worktrees. It never stashes,
// resets, cleans, commits, pushes, or changes the original checkout.
package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type Worktree struct{ Path, Branch, BaseSHA, GitPointer string }

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
var shaPattern = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

func git(ctx context.Context, root string, args ...string) (string, error) {
	argv := append([]string{"-C", root, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(ctx, "/usr/bin/git", argv...)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

// VerifyBase observes only a specific commit in the approved repository.
func VerifyBase(ctx context.Context, root, baseSHA string) error {
	if !shaPattern.MatchString(baseSHA) {
		return errors.New("invalid base SHA")
	}
	canonical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	observed, err := git(ctx, canonical, "rev-parse", "--show-toplevel")
	if err != nil || observed != canonical {
		return errors.New("project root must be Git repository root")
	}
	found, err := git(ctx, canonical, "rev-parse", "--verify", baseSHA+"^{commit}")
	if err != nil || found != baseSHA {
		return errors.New("base commit not verified")
	}
	return nil
}
func refuseFilters(ctx context.Context, root string) error {
	cmd := exec.CommandContext(ctx, "/usr/bin/git", "-C", root, "config", "--name-only", "--get-regexp", `^filter\..*\.(process|smudge|clean)$`)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0"}
	out, err := cmd.Output()
	if err == nil && len(strings.TrimSpace(string(out))) > 0 {
		return errors.New("repository has external Git filters; safe automated checkout is disabled")
	}
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return errors.New("cannot verify repository filter configuration")
		}
	}
	return nil
}
func Prepare(ctx context.Context, root, leaseRoot, runID, baseSHA string) (Worktree, error) {
	var ws Worktree
	if !idPattern.MatchString(runID) || !shaPattern.MatchString(baseSHA) {
		return ws, errors.New("invalid run ID or base SHA")
	}
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ws, err
	}
	observed, err := git(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return ws, err
	}
	if observed != root {
		return ws, errors.New("project root must be Git repository root")
	}
	found, err := git(ctx, root, "rev-parse", "--verify", baseSHA+"^{commit}")
	if err != nil || found != baseSHA {
		return ws, errors.New("base commit not verified")
	}
	if err = refuseFilters(ctx, root); err != nil {
		return ws, err
	}
	if err = os.MkdirAll(leaseRoot, 0700); err != nil {
		return ws, err
	}
	leaseRoot, err = filepath.EvalSymlinks(leaseRoot)
	if err != nil {
		return ws, err
	}
	rel, err := filepath.Rel(root, leaseRoot)
	if err != nil {
		return ws, err
	}
	if rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..") {
		return ws, errors.New("lease root must be outside source repository")
	}
	path := filepath.Join(leaseRoot, runID)
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		return ws, errors.New("workspace path already exists or is inaccessible")
	}
	branch := "shigoto/" + runID
	// Disable repo-configured hooks for the creation operation.
	if _, err = git(ctx, root, "-c", "core.hooksPath=/dev/null", "worktree", "add", "-b", branch, path, baseSHA); err != nil {
		return ws, err
	}
	actual, err := git(ctx, path, "rev-parse", "HEAD")
	if err != nil || actual != baseSHA {
		return ws, errors.New("retained workspace base verification failed")
	}
	pointer, err := os.ReadFile(filepath.Join(path, ".git"))
	if err != nil {
		return ws, err
	}
	return Worktree{Path: path, Branch: branch, BaseSHA: baseSHA, GitPointer: string(pointer)}, nil
}
func Status(ctx context.Context, ws Worktree) (string, error) {
	if !filepath.IsAbs(ws.Path) || ws.Branch == "" || !shaPattern.MatchString(ws.BaseSHA) || ws.GitPointer == "" {
		return "", errors.New("invalid workspace")
	}
	pointerPath := filepath.Join(ws.Path, ".git")
	info, statErr := os.Lstat(pointerPath)
	if statErr != nil || !info.Mode().IsRegular() || info.Size() > 4096 {
		return "", errors.New("worktree metadata changed")
	}
	pointer, readErr := os.ReadFile(pointerPath)
	if readErr != nil || string(pointer) != ws.GitPointer {
		return "", errors.New("worktree metadata changed")
	}
	actual, err := git(ctx, ws.Path, "branch", "--show-current")
	if err != nil {
		return "", err
	}
	if actual != ws.Branch {
		return "", errors.New("workspace branch mismatch")
	}
	if err = refuseFilters(ctx, ws.Path); err != nil {
		return "", err
	}
	return git(ctx, ws.Path, "status", "--porcelain=v1", "--untracked-files=all")
}
