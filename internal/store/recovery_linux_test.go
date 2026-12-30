//go:build linux

package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/rahul02dahiya/shigoto/internal/domain"
)

func TestRecoveryProof(t *testing.T) {
	old := runOwner{boot: "boot", namespace: "pid:[1]", pid: 10, start: "123"}
	now := runOwner{boot: "boot", namespace: "pid:[1]", pid: 20, start: "456"}
	live := func(int) (string, error) { return "123", nil }
	dead := func(int) (string, error) { return "", os.ErrNotExist }
	reused := func(int) (string, error) { return "999", nil }
	unknown := func(int) (string, error) { return "", errors.New("permission denied") }
	if recoverableOwner(old, now, "", live) == nil {
		t.Fatal("live owner released")
	}
	if recoverableOwner(old, now, "", unknown) == nil {
		t.Fatal("ambiguous owner released")
	}
	if recoverableOwner(old, now, "/retained", dead) == nil {
		t.Fatal("orphan allocated run released")
	}
	if recoverableOwner(old, now, "", dead) != nil {
		t.Fatal("preallocation orphan not recoverable")
	}
	if recoverableOwner(old, now, "", reused) != nil {
		t.Fatal("PID reuse not distinguished")
	}
	now.namespace = "pid:[2]"
	if recoverableOwner(old, now, "", dead) == nil {
		t.Fatal("other PID namespace released")
	}
	now.boot = "newboot"
	if recoverableOwner(old, now, "/retained", live) != nil {
		t.Fatal("prior boot not recoverable")
	}
	if recoverableOwner(runOwner{}, now, "", dead) == nil {
		t.Fatal("legacy unproven run released")
	}
}

func TestRecoverProcessReleasesOnlyInactiveLease(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Register(ctx, domain.Project{ID: "demo", Name: "demo", Root: t.TempDir(), Source: "local"}); err != nil {
		t.Fatal(err)
	}
	newRun := func() (domain.Task, string) {
		t.Helper()
		task, e := s.Create(ctx, domain.Task{ProjectID: "demo", Instruction: "inspect"})
		if e != nil {
			t.Fatal(e)
		}
		p := Plan{TaskID: task.ID, Hash: "hash", Markdown: "preview", Kind: "offline-process"}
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
		id, e := s.StartProcess(ctx, task, p.Hash, 1, 1)
		if e != nil {
			t.Fatal(e)
		}
		return task, id
	}
	task, id := newRun()
	if err = s.RecoverProcess(ctx, task.ID, id); err == nil {
		t.Fatal("live owner released")
	}
	if err = s.RecordWorkspace(ctx, task.ID, id, "/retained", "branch"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE runs SET owner_boot='previous-boot' WHERE task_id=?", task.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.RecoverProcess(ctx, task.ID, "wrong"); err == nil {
		t.Fatal("wrong lease accepted")
	}
	if err = s.RecoverProcess(ctx, task.ID, id); err != nil {
		t.Fatal(err)
	}
	state, err := s.Get(ctx, task.ID)
	if err != nil || state.State != domain.Interrupted {
		t.Fatalf("unexpected state %+v %v", state, err)
	}
	r, err := s.GetRun(ctx, task.ID)
	if err != nil || r.Workspace != "/retained" || r.State != "interrupted" {
		t.Fatalf("run not retained: %+v %v", r, err)
	}
	newRun()
}

func TestRecoverReviewRequiresNewApproval(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Register(ctx, domain.Project{ID: "demo", Name: "demo", Root: t.TempDir(), Source: "local"}); err != nil {
		t.Fatal(err)
	}
	task, err := s.Create(ctx, domain.Task{ProjectID: "demo", Instruction: "change", Agent: "coder"})
	if err != nil {
		t.Fatal(err)
	}
	p := Plan{TaskID: task.ID, Hash: "hash", Markdown: "preview", Kind: "offline-process", ReviewRequired: true}
	if err = s.SaveDraftPlan(ctx, task, p); err != nil {
		t.Fatal(err)
	}
	task, err = s.Get(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Approve(ctx, task, p.Hash); err != nil {
		t.Fatal(err)
	}
	task, err = s.Get(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	run, err := s.StartProcess(ctx, task, p.Hash, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.FinishProcess(ctx, task.ID, run, domain.Completed, 0, 0, "uncommitted", "", ""); err != nil {
		t.Fatal(err)
	}
	r, err := s.CreateReview(ctx, Review{TaskID: task.ID, Reviewer: "reviewer", Hash: "reviewhash", SnapshotHash: "snapshot", Markdown: "review"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ApproveReview(ctx, r); err != nil {
		t.Fatal(err)
	}
	if err = s.StartReview(ctx, r, 1, 1); err != nil {
		t.Fatal(err)
	}
	if err = s.RecoverReview(ctx, task.ID, r.ID); err == nil {
		t.Fatal("live review recovered")
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE reviews SET owner_boot='previous-boot' WHERE id=?", r.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.RecoverReview(ctx, task.ID, "wrong"); err == nil {
		t.Fatal("wrong review recovered")
	}
	if err = s.RecoverReview(ctx, task.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	old, err := s.Review(ctx, task.ID)
	if err != nil || old.State != "interrupted" || old.Verdict != "" {
		t.Fatalf("unexpected review %+v %v", old, err)
	}
	task, err = s.Get(ctx, task.ID)
	if err != nil || task.State != domain.Completed || task.ReviewState != "pending" {
		t.Fatalf("unexpected task %+v %v", task, err)
	}
	if err = s.StartReview(ctx, r, 1, 1); err == nil {
		t.Fatal("interrupted review replayed")
	}
	if _, err = s.CreateCommitApproval(ctx, CommitApproval{TaskID: task.ID, SnapshotHash: r.SnapshotHash, Hash: "commit", Message: "commit"}); err == nil {
		t.Fatal("review interruption permitted commit")
	}
	fresh, err := s.CreateReview(ctx, Review{TaskID: task.ID, Reviewer: "reviewer", Hash: "newreviewhash", SnapshotHash: r.SnapshotHash, Markdown: "review again"})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.ApproveReview(ctx, fresh); err != nil {
		t.Fatal(err)
	}
	if err = s.StartReview(ctx, fresh, 1, 1); err != nil {
		t.Fatal(err)
	}
}
