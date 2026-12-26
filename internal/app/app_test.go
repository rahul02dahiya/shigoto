package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

func TestParse(t *testing.T) {
	r, e := Parse("@mode:plan @agent:fake inspect @mode:code literally")
	if e != nil || r.Agent != "fake" || r.Mode != "plan" || r.Instruction != "inspect @mode:code literally" {
		t.Fatalf("%+v %v", r, e)
	}
	for _, input := range []string{"@agent:fake @agent:other test", "@unknown:x run", "@mode:plan", ""} {
		if _, err := Parse(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
	r, e = Parse("@@mode:code literal")
	if e != nil || r.Instruction != "@mode:code literal" {
		t.Fatalf("%+v %v", r, e)
	}
}
func TestDraftIsolation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := store.Open(ctx, filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Service{Store: db, Config: config.Config{Main: config.Main{Projects: []config.Project{{ID: "a", Root: filepath.Join(dir, "a"), Source: "local"}, {ID: "b", Root: filepath.Join(dir, "b"), Source: "local"}}}, Agents: []config.Agent{{ID: "fake", Enabled: true, SupportedModes: []string{"plan"}}}, Modes: []config.Mode{{ID: "plan"}, {ID: "code"}}}}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateDraft(ctx, "a", "@agent:fake @mode:code wrong"); err == nil {
		t.Fatal("accepted incompatible mode")
	}
	task, err := s.CreateDraft(ctx, "a", "@agent:fake @mode:plan Read repo")
	if err != nil {
		t.Fatal(err)
	}
	if task.State != domain.Draft || task.GitState != "none" {
		t.Fatalf("unexpected %+v", task)
	}
	if _, err = s.CreateDraft(ctx, "b", "Review docs"); err != nil {
		t.Fatal(err)
	}
	rows, err := db.List(ctx, "a")
	if err != nil || len(rows) != 1 || rows[0].ID != task.ID {
		t.Fatalf("%+v %v", rows, err)
	}
}
