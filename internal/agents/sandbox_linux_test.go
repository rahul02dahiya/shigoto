//go:build linux

package agents

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOfflineSandboxBoundary(t *testing.T) {
	if _, err := VerifySandbox(); err != nil {
		t.Skipf("sandbox unavailable: %v", err)
	}
	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("system Python unavailable for the synthetic wrapper")
	}
	root := t.TempDir()
	worktree := filepath.Join(root, "workspace")
	if err := os.Mkdir(worktree, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, ".git"), []byte("synthetic git pointer"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "unmounted-host-sentinel")
	if err := os.WriteFile(outside, []byte("fixture only"), 0600); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(root, "fixture.py")
	content := `#!/usr/bin/python3
import json, os, pathlib, sys
r = json.load(sys.stdin)
assert not os.path.exists(r["prompt"])
assert "SHIGOTO_SYNTHETIC_SECRET" not in os.environ
try:
    assert pathlib.Path("/workspace/.git").read_bytes() == b""
except PermissionError:
    pass
try:
    pathlib.Path("/workspace/.git").write_bytes(b"tamper")
except OSError:
    pass
# Sink writes, if allowed by the host device policy, cannot reach the
# underlying pointer; the Go test verifies its content remains unchanged.
assert os.environ["HOME"] == "/home/shigoto"
def emit(seq, kind):
    print(json.dumps({"v":1,"runId":r["runId"],"seq":seq,"type":kind,"ts":"2026-01-01T00:00:00Z","payload":{}}), flush=True)
emit(1, "started")
if "write_workspace" in r["allowedTools"]:
    pathlib.Path("result.txt").write_text("fixture")
else:
    try:
        pathlib.Path("readonly.txt").write_text("not permitted")
    except OSError:
        pass
    else:
        raise RuntimeError("read-only workspace was writable")
emit(2, "completed")
`
	if err := os.WriteFile(wrapper, []byte(content), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHIGOTO_SYNTHETIC_SECRET", "not-a-real-secret")
	for _, writes := range []bool{false, true} {
		result, err := RunOffline(context.Background(), Request{SchemaVersion: 1, RunID: "synthetic", Prompt: outside}, worktree, wrapper, nil, writes, 10*time.Second)
		if err != nil {
			if strings.Contains(result.Logs, "bwrap:") && (strings.Contains(result.Logs, "Operation not permitted") || strings.Contains(result.Logs, "No permissions to create") || strings.Contains(result.Logs, "user namespaces")) {
				t.Skipf("host forbids sandbox; no fallback: %s", result.Logs)
			}
			t.Fatalf("sandbox fixture failed: %+v %v", result, err)
		}
		if result.ExitCode != 0 || result.EventCount != 2 {
			t.Fatalf("unexpected result: %+v", result)
		}
	}
	if b, err := os.ReadFile(filepath.Join(worktree, "result.txt")); err != nil || string(b) != "fixture" {
		t.Fatalf("isolated write not retained: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(worktree, ".git")); err != nil || string(b) != "synthetic git pointer" {
		t.Fatalf("Git pointer changed: %q %v", b, err)
	}
}
