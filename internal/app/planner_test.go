package app

import (
	"context"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
	"path/filepath"
	"testing"
)

func TestFixtureApproval(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := Service{Store: db, Config: config.Config{Main: config.Main{Projects: []config.Project{{ID: "demo", Root: t.TempDir(), Source: "local"}}}, Agents: []config.Agent{{ID: "fake", Adapter: "fake", Enabled: true, SupportedModes: []string{"plan"}}}, Modes: []config.Mode{{ID: "plan"}}}}
	if err = s.RegisterProjects(ctx); err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateDraft(ctx, "demo", "@agent:fake @mode:plan Inspect")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.FixturePlan(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RunFixture(ctx, task.ID, p.Hash); err == nil {
		t.Fatal("unapproved run")
	}
	if err = s.ApproveFixture(ctx, task.ID, "wrong"); err == nil {
		t.Fatal("wrong hash")
	}
	s.Config.Agents[0].Models = []string{"different"}
	if err = s.ApproveFixture(ctx, task.ID, p.Hash); err == nil {
		t.Fatal("stale config approval")
	}
	s.Config.Agents[0].Models = nil
	if err = s.ApproveFixture(ctx, task.ID, p.Hash); err != nil {
		t.Fatal(err)
	}
	if err = s.RunFixture(ctx, task.ID, p.Hash); err != nil {
		t.Fatal(err)
	}
	now, err := db.Get(ctx, task.ID)
	if err != nil || now.State != domain.Completed {
		t.Fatalf("%+v %v", now, err)
	}
	if err = s.RunFixture(ctx, task.ID, p.Hash); err == nil {
		t.Fatal("duplicate execution")
	}
}
