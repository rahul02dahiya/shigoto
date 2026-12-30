package store

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"time"
)

type Run struct {
	TaskID, RunID, Workspace, Branch, State, Logs, Error string
	ExitCode                                             sql.NullInt64
	EventCount                                           int
}

func (s *Store) StartProcess(ctx context.Context, t domain.Task, hash string, maxParallel, maxPerProject int) (string, error) {
	if maxParallel < 1 || maxPerProject < 1 || maxPerProject > maxParallel {
		return "", errors.New("invalid process concurrency limits")
	}
	if t.State != domain.Queued {
		return "", errors.New("process requires queued task")
	}
	owner, err := currentRunOwner()
	if err != nil {
		return "", err
	}
	runID, err := domain.ID()
	if err != nil {
		return "", err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var approved sql.NullString
	var actual, kind string
	if err = tx.QueryRowContext(ctx, "SELECT hash,approved_at,kind FROM plans WHERE task_id=?", t.ID).Scan(&actual, &approved, &kind); err != nil {
		return "", err
	}
	if !approved.Valid || actual != hash || kind != "offline-process" {
		return "", errors.New("exact process approval required")
	}
	var overall, projectCount int
	if err = tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM tasks WHERE state='running')+(SELECT count(*) FROM reviews WHERE state='running')").Scan(&overall); err != nil {
		return "", err
	}
	if err = tx.QueryRowContext(ctx, "SELECT (SELECT count(*) FROM tasks WHERE project_id=? AND state='running')+(SELECT count(*) FROM reviews JOIN tasks ON tasks.id=reviews.task_id WHERE project_id=? AND reviews.state='running')", t.ProjectID, t.ProjectID).Scan(&projectCount); err != nil {
		return "", err
	}
	if overall >= maxParallel || projectCount >= maxPerProject {
		return "", ErrConcurrencyLimit
	}
	if err = move(ctx, tx, t, domain.Running); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO runs(task_id,run_id,state,started_at,owner_boot,owner_namespace,owner_pid,owner_start) VALUES(?,?,?,?,?,?,?,?)", t.ID, runID, "running", time.Now().UTC().Format(time.RFC3339Nano), owner.boot, owner.namespace, owner.pid, owner.start); err != nil {
		return "", err
	}
	return runID, tx.Commit()
}
func (s *Store) RecordWorkspace(ctx context.Context, id, runID, path, branch string) error {
	r, err := s.db.ExecContext(ctx, "UPDATE runs SET workspace=?,branch=? WHERE task_id=? AND run_id=? AND state='running' AND workspace=''", path, branch, id, runID)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("run lease changed")
	}
	return nil
}
func (s *Store) FinishProcess(ctx context.Context, id, runID string, to domain.State, exitCode, eventCount int, gitState, logs, errorText string) error {
	if to != domain.Completed && to != domain.Failed && to != domain.Cancelled && to != domain.Interrupted {
		return errors.New("invalid terminal run state")
	}
	if gitState != "none" && gitState != "uncommitted" && gitState != "unknown" {
		return errors.New("invalid git state")
	}
	if len(logs) > 64*1024 || len(errorText) > 4096 {
		return errors.New("run evidence too large")
	}
	t, err := s.Get(ctx, id)
	if err != nil {
		return err
	}
	if t.State != domain.Running {
		return errors.New("task not running")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, "UPDATE runs SET state=?,finished_at=?,exit_code=?,event_count=?,logs=?,error=? WHERE task_id=? AND run_id=? AND state='running'", to, time.Now().UTC().Format(time.RFC3339Nano), exitCode, eventCount, logs, errorText, id, runID)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("run lease changed")
	}
	if err = move(ctx, tx, t, to); err != nil {
		return err
	}
	reviewState := "not_requested"
	var requested bool
	if err = tx.QueryRowContext(ctx, "SELECT review_required FROM plans WHERE task_id=?", id).Scan(&requested); err != nil {
		return err
	}
	if requested {
		if to == domain.Completed {
			reviewState = "pending"
		} else {
			reviewState = "failed"
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE tasks SET git_state=?,review_state=? WHERE id=?", gitState, reviewState, id); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) GetRun(ctx context.Context, id string) (Run, error) {
	var r Run
	err := s.db.QueryRowContext(ctx, "SELECT task_id,run_id,workspace,branch,state,exit_code,event_count,logs,error FROM runs WHERE task_id=?", id).Scan(&r.TaskID, &r.RunID, &r.Workspace, &r.Branch, &r.State, &r.ExitCode, &r.EventCount, &r.Logs, &r.Error)
	return r, err
}
