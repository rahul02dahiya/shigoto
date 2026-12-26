package store

import (
	"context"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"path/filepath"
	"testing"
)

func TestPersistenceAndVersion(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Register(ctx, domain.Project{ID: "p", Name: "p", Root: "/synthetic", Source: "local"}); err != nil {
		t.Fatal(err)
	}
	task, err := s.Create(ctx, domain.Task{ProjectID: "p", Instruction: "draft"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Transition(ctx, task.ID, 1, domain.Running); err == nil {
		t.Fatal("bypassed state machine")
	}
	if err = s.Transition(ctx, task.ID, 1, domain.Planning); err != nil {
		t.Fatal(err)
	}
	if err = s.Transition(ctx, task.ID, 1, domain.Ready); err == nil {
		t.Fatal("accepted stale version")
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.List(ctx, "p")
	if err != nil || len(rows) != 1 || rows[0].State != domain.Planning || rows[0].Version != 2 {
		t.Fatalf("%+v %v", rows, err)
	}
	var n int
	if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM events WHERE task_id=?", task.ID).Scan(&n); err != nil || n != 2 {
		t.Fatalf("events=%d err=%v", n, err)
	}
}
