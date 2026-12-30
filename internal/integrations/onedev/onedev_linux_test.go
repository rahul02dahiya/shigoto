//go:build linux

package onedev

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fixture(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tod")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAssignedReadOnlyBridge(t *testing.T) {
	t.Setenv("CODEX_API_KEY", "not-for-tod")
	path := fixture(t, `
[ "$#" = 7 ] && [ "$1" = issues ] && [ "$2" = --project ] &&
[ "$3" = parent/project ] && [ "$4" = --page ] && [ "$5" = 2 ] &&
[ "$6" = --format ] && [ "$7" = json ] && [ -z "$CODEX_API_KEY" ] || exit 7
printf '%s' '[{"number":3,"title":"Synthetic issue","state":"open","html_url":"https://example.invalid/issues/3"}]'
`)
	c, err := New(path, true)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := c.Assigned(context.Background(), "parent/project", 2)
	if err != nil || len(rows) != 1 || rows[0].Number != 3 {
		t.Fatalf("%+v %v", rows, err)
	}
	for _, repo := range []string{"../private", "project;echo x", "--help", "a//b", "/a"} {
		if _, err := c.Assigned(context.Background(), repo, 1); err == nil {
			t.Errorf("accepted invalid project %q", repo)
		}
	}
	if _, err := c.Assigned(context.Background(), "parent/project", 0); err == nil {
		t.Fatal("accepted page zero")
	}
}

func TestRejectUnsafeBridgeAndMalformedResults(t *testing.T) {
	path := fixture(t, "printf '{}'")
	if _, err := New(path, false); err == nil {
		t.Fatal("untrusted bridge accepted")
	}
	c, err := New(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Assigned(context.Background(), "demo", 1); err == nil {
		t.Fatal("accepted invalid response")
	}
	if err := os.Chmod(path, 0777); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Assigned(context.Background(), "demo", 1); err == nil {
		t.Fatal("accepted group-writable executable")
	}
}

func TestBoundedAndCancelled(t *testing.T) {
	path := fixture(t, "while :; do printf '%01024d' 1; done")
	c, err := New(path, true)
	if err != nil {
		t.Fatal(err)
	}
	c.timeout = 2 * time.Second
	if _, err := c.Assigned(context.Background(), "demo", 1); err == nil {
		t.Fatal("accepted oversized output")
	}
	c, err = New(fixture(t, "sleep 10"), true)
	if err != nil {
		t.Fatal(err)
	}
	c.timeout = 50 * time.Millisecond
	start := time.Now()
	if _, err := c.Assigned(context.Background(), "demo", 1); err == nil || time.Since(start) > 3*time.Second {
		t.Fatal("timeout failed")
	}
}
