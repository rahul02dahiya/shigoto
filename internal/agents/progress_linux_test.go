//go:build linux

package agents

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/config"
)

func TestLiveOfflineProgress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	seen := make(chan Progress, 32)
	ctx = WithProgress(ctx, func(p Progress) { seen <- p })
	done := make(chan error, 1)
	fixture := filepath.Join(t.TempDir(), "wrapper")
	source := "#!/bin/sh\ncat >/dev/null\nprintf '%s\\n' '{\"v\":1,\"runId\":\"fixture\",\"seq\":1,\"type\":\"started\",\"ts\":\"2026-01-01T00:00:00Z\",\"payload\":{}}' '{\"v\":1,\"runId\":\"fixture\",\"seq\":2,\"type\":\"progress\",\"ts\":\"2026-01-01T00:00:00Z\",\"payload\":{\"text\":\"live-fixture-log\"}}'\nsleep 20\n"
	if e := os.WriteFile(fixture, []byte(source), 0700); e != nil {
		t.Fatal(e)
	}
	go func() {
		_, e := runCommand(ctx, fixture, nil, nil, Request{SchemaVersion: 1, RunID: "fixture", Prompt: "synthetic"}, 25*time.Second)
		done <- e
	}()
	timer := time.After(5 * time.Second)
	for {
		select {
		case p := <-seen:
			if p.EventCount == 2 && strings.Contains(p.Logs, "live-fixture-log") {
				cancel()
				select {
				case e := <-done:
					if e == nil {
						t.Fatal("expected cancelled")
					}
					return
				case <-time.After(5 * time.Second):
					t.Fatal("cancel did not finish")
				}
			}
		case e := <-done:
			t.Fatalf("finished before live evidence: %v", e)
		case <-timer:
			t.Fatal("live progress missing")
		}
	}
}

func TestNativeProgressDoesNotRevealPayload(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	seen := make(chan Progress, 32)
	ctx = WithProgress(ctx, func(p Progress) { seen <- p })
	path := filepath.Join(t.TempDir(), "provider")
	script := "#!/bin/sh\ncat >/dev/null\nprintf '%s\\n' '{\"type\":\"tool.started\",\"secret\":\"SYNTHETIC_PRIVATE_VALUE\"}'\nsleep 20\n"
	if e := os.WriteFile(path, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	a := config.Agent{Adapter: "native-cli-v1", Provider: "codex", AuthMode: "session", NativeTrust: true}
	root := t.TempDir()
	done := make(chan error, 1)
	go func() { _, e := RunNative(ctx, a, path, root, "synthetic", false, 25*time.Second); done <- e }()
	timer := time.After(5 * time.Second)
	for {
		select {
		case p := <-seen:
			if strings.Contains(p.Logs, "SYNTHETIC_PRIVATE_VALUE") || strings.Contains(p.Logs, "tool.started") {
				t.Fatal("raw native evidence leaked")
			}
			if p.EventCount == 1 {
				cancel()
				select {
				case e := <-done:
					if e == nil {
						t.Fatal("expected cancelled")
					}
					return
				case <-time.After(5 * time.Second):
					t.Fatal("cancel did not finish")
				}
			}
		case e := <-done:
			t.Fatal(fmt.Errorf("finished before live count: %w", e))
		case <-timer:
			t.Fatal("live native progress missing")
		}
	}
}
