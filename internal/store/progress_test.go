package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/rahul02dahiya/shigoto/internal/domain"
)

func TestRecordProgressLease(t *testing.T) {
	ctx := context.Background()
	s, e := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Register(ctx, domain.Project{ID: "p", Name: "p", Root: "/synthetic", Source: "local"}); e != nil {
		t.Fatal(e)
	}
	task, e := s.Create(ctx, domain.Task{ProjectID: "p", Instruction: "draft"})
	if e != nil {
		t.Fatal(e)
	}
	p := Plan{TaskID: task.ID, Kind: "offline-process", Hash: "hash", Markdown: "preview"}
	if e = s.SaveDraftPlan(ctx, task, p); e != nil {
		t.Fatal(e)
	}
	task, e = s.Get(ctx, task.ID)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Approve(ctx, task, p.Hash); e != nil {
		t.Fatal(e)
	}
	task, e = s.Get(ctx, task.ID)
	if e != nil {
		t.Fatal(e)
	}
	run, e := s.StartProcess(ctx, task, p.Hash, 1, 1)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.RecordProgress(ctx, task.ID, "wrong", 1, "private"); e == nil {
		t.Fatal("wrong lease")
	}
	if e = s.RecordProgress(ctx, task.ID, run, 2, "live evidence"); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordProgress(ctx, task.ID, run, 1, "stale"); e == nil {
		t.Fatal("regressed evidence")
	}
	row, e := s.GetRun(ctx, task.ID)
	if e != nil || row.EventCount != 2 || row.Logs != "live evidence" {
		t.Fatalf("%+v %v", row, e)
	}
	if e = s.FinishProcess(ctx, task.ID, run, domain.Completed, 0, 3, "none", "terminal", ""); e != nil {
		t.Fatal(e)
	}
	if e = s.RecordProgress(ctx, task.ID, run, 4, "late"); e == nil {
		t.Fatal("terminal overwritten")
	}
	row, e = s.GetRun(ctx, task.ID)
	if e != nil || row.Logs != "terminal" || row.EventCount != 3 {
		t.Fatalf("%+v %v", row, e)
	}
}
