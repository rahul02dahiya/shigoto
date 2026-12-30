//go:build linux

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

func TestPrivateMarkdownPlanRevision(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, filepath.Join(dir, "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Service{Store: db, Config: config.Config{
		Main:   config.Main{Projects: []config.Project{{ID: "demo", Root: t.TempDir(), Source: "local"}}},
		Agents: []config.Agent{{ID: "fake", Adapter: "fake", Enabled: true, SupportedModes: []string{"plan"}}},
		Modes:  []config.Mode{{ID: "plan"}},
	}}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateDraft(ctx, "demo", "@agent:fake @mode:plan inspect")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.FixturePlan(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	path, err := s.ExportPlan(ctx, task.ID, dir)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("unexpected file permissions: %v %v", info, err)
	}
	if _, err = s.ExportPlan(ctx, task.ID, dir); err == nil {
		t.Fatal("overwrote export")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(strings.Replace(string(b), "Project: demo", "Project: other", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportPlan(ctx, task.ID, dir); err == nil {
		t.Fatal("modified immutable preview accepted")
	}
	notes := "Review the local fixture."
	if err = os.WriteFile(path, append(b, []byte(notes)...), 0600); err != nil {
		t.Fatal(err)
	}
	changed, err := s.ImportPlan(ctx, task.ID, dir)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Hash == p.Hash || changed.Notes != notes || !strings.HasSuffix(changed.Markdown, notes) {
		t.Fatalf("unbound edits: %+v", changed)
	}
	if err = s.ApproveFixture(ctx, task.ID, p.Hash); err == nil {
		t.Fatal("old approval accepted")
	}
	if _, err = s.ImportPlan(ctx, task.ID, dir); err == nil {
		t.Fatal("stale export imported")
	}
	if _, err = s.ExportPlan(ctx, task.ID, dir); err != nil {
		t.Fatal(err)
	}
	if err = s.ApproveFixture(ctx, task.ID, changed.Hash); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ImportPlan(ctx, task.ID, dir); err == nil {
		t.Fatal("approved revision changed")
	}
	if err = s.RunFixture(ctx, task.ID, changed.Hash); err != nil {
		t.Fatal(err)
	}
}

func TestPlanPathRefusesSymlinkDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "plans")); err != nil {
		t.Fatal(err)
	}
	p := store.Plan{TaskID: strings.Repeat("a", 32), Hash: strings.Repeat("b", 64)}
	if _, err := privatePlanPath(dir, p); err == nil {
		t.Fatal("symlinked plans directory accepted")
	}
}
