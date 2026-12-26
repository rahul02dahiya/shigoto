package workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetainDirtyOriginal(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	ctx := context.Background()
	command := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", root}, args...)...)
		b, e := c.CombinedOutput()
		if e != nil {
			t.Fatalf("%v: %s", e, b)
		}
		return strings.TrimSpace(string(b))
	}
	command("init", "-b", "main")
	command("config", "user.email", "fixture@example.invalid")
	command("config", "user.name", "Fixture")
	f := filepath.Join(root, "file.txt")
	if err := os.WriteFile(f, []byte("base"), 0600); err != nil {
		t.Fatal(err)
	}
	command("add", "file.txt")
	command("commit", "-m", "fixture")
	base := command("rev-parse", "HEAD")
	if err := os.WriteFile(f, []byte("dirty original"), 0600); err != nil {
		t.Fatal(err)
	}
	lease := t.TempDir()
	a, err := Prepare(ctx, root, lease, "a", base)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Prepare(ctx, root, lease, "b", base)
	if err != nil {
		t.Fatal(err)
	}
	if a.Path == b.Path || a.Branch == b.Branch {
		t.Fatal("workspace not isolated")
	}
	if err := os.WriteFile(filepath.Join(a.Path, "file.txt"), []byte("agent change"), 0600); err != nil {
		t.Fatal(err)
	}
	diff, err := Status(ctx, a)
	if err != nil || !strings.Contains(diff, "file.txt") {
		t.Fatalf("%q %v", diff, err)
	}
	for path, want := range map[string]string{f: "dirty original", filepath.Join(b.Path, "file.txt"): "base"} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("%q %s %v", path, data, err)
		}
	}
	if _, err = Prepare(ctx, root, lease, "a", base); err == nil {
		t.Fatal("duplicate lease accepted")
	}
	if command("branch", "--show-current") != "main" {
		t.Fatal("original branch changed")
	}
}

func TestRepositoryExternalFilterRejected(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	cmd := func(args ...string) string {
		t.Helper()
		b, e := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatalf("%v %s", e, b)
		}
		return strings.TrimSpace(string(b))
	}
	cmd("init", "-b", "main")
	cmd("config", "user.email", "fixture@example.invalid")
	cmd("config", "user.name", "Fixture")
	cmd("commit", "--allow-empty", "-m", "fixture")
	sha := cmd("rev-parse", "HEAD")
	cmd("config", "filter.example.smudge", "false")
	if _, err := Prepare(context.Background(), root, t.TempDir(), "filtered", sha); err == nil {
		t.Fatal("external filter permitted")
	}
}

func TestLocalCommitRejectsNormalizedUnapprovedBlob(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	cmd := func(args ...string) string {
		t.Helper()
		b, e := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if e != nil {
			t.Fatalf("%v %s", e, b)
		}
		return strings.TrimSpace(string(b))
	}
	cmd("init", "-b", "main")
	cmd("config", "user.email", "fixture@example.invalid")
	cmd("config", "user.name", "Fixture")
	cmd("config", "core.autocrlf", "true")
	cmd("commit", "--allow-empty", "-m", "fixture")
	base := cmd("rev-parse", "HEAD")
	ws, err := Prepare(ctx, root, t.TempDir(), "normalization", base)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(ws.Path, "crlf.txt"), []byte("alpha\r\nbeta\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	snap, err := Inspect(ctx, ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = LocalCommit(ctx, ws, snap.Hash, "must not normalize"); err == nil || !strings.Contains(err.Error(), "staged blob differs") {
		t.Fatalf("expected normalization rejection, got %v", err)
	}
	if cmd("rev-parse", ws.Branch) != base {
		t.Fatal("branch changed despite rejected blob")
	}
}
