package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/domain"
)

type Review struct{ ID, TaskID, Reviewer, Hash, SnapshotHash, Markdown, State, Verdict, Logs, Error string }
type CommitApproval struct{ ID, TaskID, Hash, SnapshotHash, Message, State, SHA string }

func event(ctx context.Context, tx *sql.Tx, taskID, kind, payload string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO events(project_id,task_id,type,payload,created_at) SELECT project_id,id,?,?,? FROM tasks WHERE id=?`, kind, payload, time.Now().UTC().Format(time.RFC3339Nano), taskID)
	return err
}
func completedUncommitted(ctx context.Context, tx *sql.Tx, id string) error {
	var state, gitState string
	if err := tx.QueryRowContext(ctx, "SELECT state,git_state FROM tasks WHERE id=?", id).Scan(&state, &gitState); err != nil {
		return err
	}
	if state != "completed" || gitState != "uncommitted" {
		return errors.New("completed uncommitted task required")
	}
	var busy int
	if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM reviews WHERE task_id=? AND state='running')+(SELECT count(*) FROM commit_approvals WHERE task_id=? AND state='running')`, id, id).Scan(&busy); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("retained worktree has a running action")
	}
	return nil
}
func (s *Store) RequestReview(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = completedUncommitted(ctx, tx, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE tasks SET review_state='pending',version=version+1 WHERE id=?", id); err != nil {
		return err
	}
	if err = event(ctx, tx, id, "review_requested", "Independent review pending"); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) CreateReview(ctx context.Context, r Review) (Review, error) {
	var err error
	r.ID, err = domain.ID()
	if err != nil {
		return r, err
	}
	r.State = "proposed"
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	if err = completedUncommitted(ctx, tx, r.TaskID); err != nil {
		return r, err
	}
	var coder string
	if err = tx.QueryRowContext(ctx, "SELECT agent FROM tasks WHERE id=?", r.TaskID).Scan(&coder); err != nil {
		return r, err
	}
	if coder == r.Reviewer || r.Reviewer == "" {
		return r, errors.New("independent reviewer required")
	}
	if _, err = tx.ExecContext(ctx, `UPDATE reviews SET state='superseded' WHERE task_id=? AND state IN ('proposed','approved')`, r.TaskID); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO reviews(id,task_id,reviewer,hash,snapshot_hash,markdown,state,created_at) VALUES(?,?,?,?,?,?,?,?)", r.ID, r.TaskID, r.Reviewer, r.Hash, r.SnapshotHash, r.Markdown, r.State, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return r, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE tasks SET review_state='pending',version=version+1 WHERE id=?", r.TaskID); err != nil {
		return r, err
	}
	if err = event(ctx, tx, r.TaskID, "review_proposed", r.ID); err != nil {
		return r, err
	}
	return r, tx.Commit()
}
func (s *Store) Review(ctx context.Context, id string) (Review, error) {
	var r Review
	err := s.db.QueryRowContext(ctx, `SELECT id,task_id,reviewer,hash,snapshot_hash,markdown,state,verdict,logs,error FROM reviews WHERE task_id=? ORDER BY created_at DESC,rowid DESC LIMIT 1`, id).Scan(&r.ID, &r.TaskID, &r.Reviewer, &r.Hash, &r.SnapshotHash, &r.Markdown, &r.State, &r.Verdict, &r.Logs, &r.Error)
	return r, err
}
func (s *Store) ApproveReview(ctx context.Context, r Review) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = completedUncommitted(ctx, tx, r.TaskID); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE reviews SET state='approved' WHERE id=? AND task_id=? AND hash=? AND state='proposed'", r.ID, r.TaskID, r.Hash)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("review approval stale")
	}
	if err = event(ctx, tx, r.TaskID, "review_approved", r.ID); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) StartReview(ctx context.Context, r Review, maxParallel, maxProject int) error {
	if maxParallel < 1 || maxProject < 1 || maxProject > maxParallel {
		return errors.New("invalid concurrency limits")
	}
	owner, err := currentRunOwner()
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = completedUncommitted(ctx, tx, r.TaskID); err != nil {
		return err
	}
	var overall, project int
	if err = tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM tasks WHERE state='running')+(SELECT count(*) FROM reviews WHERE state='running')`).Scan(&overall); err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM tasks WHERE project_id=(SELECT project_id FROM tasks WHERE id=?) AND state='running')+(SELECT count(*) FROM reviews JOIN tasks ON tasks.id=reviews.task_id WHERE project_id=(SELECT project_id FROM tasks WHERE id=?) AND reviews.state='running')`, r.TaskID, r.TaskID).Scan(&project); err != nil {
		return err
	}
	if overall >= maxParallel || project >= maxProject {
		return errors.New("review concurrency limit reached; remains pending")
	}
	q, err := tx.ExecContext(ctx, "UPDATE reviews SET state='running',owner_boot=?,owner_namespace=?,owner_pid=?,owner_start=? WHERE id=? AND task_id=? AND hash=? AND state='approved'", owner.boot, owner.namespace, owner.pid, owner.start, r.ID, r.TaskID, r.Hash)
	if err != nil {
		return err
	}
	n, err := q.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("review is not approved")
	}
	return tx.Commit()
}
func (s *Store) FinishReview(ctx context.Context, r Review, verdict, logs, failure string) error {
	state, taskState := "failed", "pending"
	if failure == "" && verdict == "approve" {
		state, taskState = "completed", "accepted"
	} else if failure == "" && verdict == "changes_requested" {
		state, taskState = "completed", "changes_requested"
	}
	if len(logs) > 64*1024 || len(failure) > 4096 {
		return errors.New("review evidence exceeds limit")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q, err := tx.ExecContext(ctx, "UPDATE reviews SET state=?,verdict=?,logs=?,error=? WHERE id=? AND task_id=? AND state='running'", state, verdict, logs, failure, r.ID, r.TaskID)
	if err != nil {
		return err
	}
	n, err := q.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("review run lease changed")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE tasks SET review_state=?,version=version+1 WHERE id=?", taskState, r.TaskID); err != nil {
		return err
	}
	if err = event(ctx, tx, r.TaskID, "review_finished", taskState); err != nil {
		return err
	}
	return tx.Commit()
}
func commitGate(ctx context.Context, tx *sql.Tx, id, snapshot string) error {
	if err := completedUncommitted(ctx, tx, id); err != nil {
		return err
	}
	var status string
	if err := tx.QueryRowContext(ctx, "SELECT review_state FROM tasks WHERE id=?", id).Scan(&status); err != nil {
		return err
	}
	if status == "not_requested" {
		return nil
	}
	if status != "accepted" {
		return errors.New("independent review is pending or changes requested")
	}
	var reviewed, state, verdict string
	if err := tx.QueryRowContext(ctx, `SELECT snapshot_hash,state,verdict FROM reviews WHERE task_id=? ORDER BY created_at DESC,rowid DESC LIMIT 1`, id).Scan(&reviewed, &state, &verdict); err != nil {
		return err
	}
	if reviewed != snapshot || state != "completed" || verdict != "approve" {
		return errors.New("review stale; request renewed review")
	}
	return nil
}
func (s *Store) CreateCommitApproval(ctx context.Context, c CommitApproval) (CommitApproval, error) {
	var err error
	c.ID, err = domain.ID()
	if err != nil {
		return c, err
	}
	c.State = "proposed"
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer tx.Rollback()
	if err = commitGate(ctx, tx, c.TaskID, c.SnapshotHash); err != nil {
		return c, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE commit_approvals SET state='superseded' WHERE task_id=? AND state='proposed'", c.TaskID); err != nil {
		return c, err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO commit_approvals(id,task_id,hash,snapshot_hash,message,state,created_at) VALUES(?,?,?,?,?,?,?)", c.ID, c.TaskID, c.Hash, c.SnapshotHash, c.Message, c.State, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return c, err
	}
	if err = event(ctx, tx, c.TaskID, "commit_proposed", c.ID); err != nil {
		return c, err
	}
	return c, tx.Commit()
}
func (s *Store) CommitApproval(ctx context.Context, id string) (CommitApproval, error) {
	var c CommitApproval
	err := s.db.QueryRowContext(ctx, `SELECT id,task_id,hash,snapshot_hash,message,state,sha FROM commit_approvals WHERE task_id=? ORDER BY created_at DESC,rowid DESC LIMIT 1`, id).Scan(&c.ID, &c.TaskID, &c.Hash, &c.SnapshotHash, &c.Message, &c.State, &c.SHA)
	return c, err
}
func (s *Store) StartCommit(ctx context.Context, c CommitApproval) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = commitGate(ctx, tx, c.TaskID, c.SnapshotHash); err != nil {
		return err
	}
	q, err := tx.ExecContext(ctx, "UPDATE commit_approvals SET state='running' WHERE id=? AND task_id=? AND hash=? AND state='proposed'", c.ID, c.TaskID, c.Hash)
	if err != nil {
		return err
	}
	n, err := q.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("local commit approval stale")
	}
	return tx.Commit()
}
func (s *Store) FinishCommit(ctx context.Context, c CommitApproval, sha string, success bool) error {
	state, gitState := "failed", "unknown"
	if success && sha != "" {
		state, gitState = "completed", "committed"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q, err := tx.ExecContext(ctx, "UPDATE commit_approvals SET state=?,sha=? WHERE id=? AND task_id=? AND state='running'", state, sha, c.ID, c.TaskID)
	if err != nil {
		return err
	}
	n, err := q.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("commit lease changed")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE tasks SET git_state=?,version=version+1 WHERE id=?", gitState, c.TaskID); err != nil {
		return err
	}
	if err = event(ctx, tx, c.TaskID, "local_commit", gitState); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) RecordNotice(ctx context.Context, id, outcome string) error {
	if outcome != "disabled" && outcome != "unavailable" && outcome != "sent" {
		return errors.New("invalid notice outcome")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = event(ctx, tx, id, "desktop_notification", outcome); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) Notice(ctx context.Context, id string) (string, error) {
	var outcome string
	err := s.db.QueryRowContext(ctx, "SELECT payload FROM events WHERE task_id=? AND type='desktop_notification' ORDER BY seq DESC LIMIT 1", id).Scan(&outcome)
	if errors.Is(err, sql.ErrNoRows) {
		return "not_attempted", nil
	}
	return outcome, err
}
