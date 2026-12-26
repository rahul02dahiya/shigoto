//go:build linux

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAdapterHelper(t *testing.T) {
	if os.Getenv("SHIGOTO_HELPER") != "1" {
		return
	}
	var r Request
	if err := json.NewDecoder(os.Stdin).Decode(&r); err != nil {
		os.Exit(3)
	}
	fmt.Printf(`{"v":1,"runId":%q,"seq":1,"type":"started","ts":"2026-01-01T00:00:00Z","payload":{}}`+"\n", r.RunID)
	if r.Prompt == "wait" {
		time.Sleep(30 * time.Second)
	}
	if r.Prompt == "malformed" {
		fmt.Println("not json")
		os.Exit(0)
	}
	if r.Prompt == "failed" {
		fmt.Printf(`{"v":1,"runId":%q,"seq":2,"type":"failed","ts":"2026-01-01T00:00:01Z","payload":{}}`+"\n", r.RunID)
		os.Exit(2)
	}
	fmt.Printf(`{"v":1,"runId":%q,"seq":2,"type":"log","ts":"2026-01-01T00:00:00Z","payload":{"text":"fixture log"}}`+"\n", r.RunID)
	fmt.Printf(`{"v":1,"runId":%q,"seq":3,"type":"completed","ts":"2026-01-01T00:00:01Z","payload":{}}`+"\n", r.RunID)
	if r.Prompt == "exit1" {
		os.Exit(1)
	}
	os.Exit(0)
}
func TestControlledProcessResults(t *testing.T) {
	for _, name := range []string{"ok", "failed", "malformed", "exit1", "wait"} {
		t.Run(name, func(t *testing.T) {
			timeout := 5 * time.Second
			if name == "wait" {
				timeout = 300 * time.Millisecond
			}
			result, err := runCommand(context.Background(), os.Args[0], []string{"-test.run=^TestAdapterHelper$"}, []string{"SHIGOTO_HELPER=1"}, Request{SchemaVersion: 1, RunID: "fixture", Prompt: name}, timeout)
			if name == "ok" {
				if err != nil || result.ExitCode != 0 || result.EventCount != 3 || !strings.Contains(result.Logs, "fixture log") {
					t.Fatalf("%+v %v", result, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("%s accepted %+v", name, result)
			}
			if name == "wait" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
		})
	}
}
func TestSandboxUnavailableFailsClosed(t *testing.T) {
	result, err := RunOffline(context.Background(), Request{SchemaVersion: 1, RunID: "x"}, "relative", "relative", nil, false, time.Second)
	if err == nil || result.ExitCode != -1 {
		t.Fatal("unsafe process launched")
	}
}

func TestControlledProcessCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	_, err := runCommand(ctx, os.Args[0], []string{"-test.run=^TestAdapterHelper$"}, []string{"SHIGOTO_HELPER=1"}, Request{SchemaVersion: 1, RunID: "fixture", Prompt: "wait"}, 5*time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled, got %v", err)
	}
}
