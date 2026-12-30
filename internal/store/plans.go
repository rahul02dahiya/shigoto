package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/domain"
)

type Plan struct {
	TaskID, Hash, Markdown, Kind, BaseSHA, Notes string
	Approved                                     bool
	ReviewRequired                               bool
}

func (s *Store) Get(ctx context.Context, id string) (domain.Task, error) {
	var t domain.Task
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT id,project_id,instruction,agent,mode,state,git_state,review_state,version,created_at FROM tasks WHERE id=?`, id).Scan(&t.ID, &t.ProjectID, &t.Instruction, &t.Agent, &t.Mode, &t.State, &t.GitState, &t.ReviewState, &t.Version, &created)
	if err != nil {
		return t, err
	}
	t.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
	return t, err
}
func (s *Store) Plan(ctx context.Context, id string) (Plan, error) {
	var p Plan
	var approved sql.NullString
	err := s.db.QueryRowContext(ctx, "SELECT task_id,hash,markdown,approved_at,kind,base_sha,review_required,notes FROM plans WHERE task_id=?", id).Scan(&p.TaskID, &p.Hash, &p.Markdown, &approved, &p.Kind, &p.BaseSHA, &p.ReviewRequired, &p.Notes)
	p.Approved = approved.Valid
	return p, err
}
func move(ctx context.Context, tx *sql.Tx, t domain.Task, to domain.State) error {
	if err := domain.ValidateTransition(t.State, to); err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, "UPDATE tasks SET state=?,version=version+1 WHERE id=? AND version=? AND state=?", to, t.ID, t.Version, t.State)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("task changed; refresh")
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO events(project_id,task_id,type,payload,created_at) VALUES(?,?,?,?,?)", t.ProjectID, t.ID, "state_changed", string(t.State)+" -> "+string(to), time.Now().UTC().Format(time.RFC3339Nano))
	return err
}
func (s *Store) SaveDraftPlan(ctx context.Context, t domain.Task, p Plan) error {
	if t.State != domain.Draft || p.TaskID != t.ID || p.Hash == "" || p.Markdown == "" {
		return errors.New("plan requires a valid draft")
	}
	if p.Kind == "" {
		p.Kind = "fixture"
	}
	if p.Kind != "fixture" && p.Kind != "offline-process" {
		return errors.New("unknown plan kind")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = move(ctx, tx, t, domain.Planning); err != nil {
		return err
	}
	t.State = domain.Planning
	t.Version++
	if _, err = tx.ExecContext(ctx, "INSERT INTO plans(task_id,hash,markdown,created_at,kind,base_sha,review_required) VALUES(?,?,?,?,?,?,?)", t.ID, p.Hash, p.Markdown, time.Now().UTC().Format(time.RFC3339Nano), p.Kind, p.BaseSHA, p.ReviewRequired); err != nil {
		return err
	}
	if err = move(ctx, tx, t, domain.Ready); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) Approve(ctx context.Context, t domain.Task, hash string) error {
	if t.State != domain.Ready {
		return errors.New("task is not awaiting approval")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, "UPDATE plans SET approved_at=? WHERE task_id=? AND hash=? AND approved_at IS NULL", time.Now().UTC().Format(time.RFC3339Nano), t.ID, hash)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("plan hash mismatch or already approved")
	}
	if err = move(ctx, tx, t, domain.Queued); err != nil {
		return err
	}
	return tx.Commit()
}

// CompleteFixture proves the lifecycle only. No subprocess, network or workspace
// write is possible. All transitions are in one transaction, guarded by approval.
func (s *Store) CompleteFixture(ctx context.Context, t domain.Task, hash string) error {
	if t.State != domain.Queued {
		return errors.New("task is not queued")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var storedHash, kind string
	var approved sql.NullString
	if err = tx.QueryRowContext(ctx, "SELECT hash,approved_at,kind FROM plans WHERE task_id=?", t.ID).Scan(&storedHash, &approved, &kind); err != nil {
		return err
	}
	if storedHash != hash || !approved.Valid || kind != "fixture" {
		return errors.New("fixture requires exact approved plan")
	}
	if err = move(ctx, tx, t, domain.Running); err != nil {
		return err
	}
	t.State = domain.Running
	t.Version++
	if err = move(ctx, tx, t, domain.Completed); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO events(project_id,task_id,type,payload,created_at) VALUES(?,?,?,?,?)", t.ProjectID, t.ID, "fixture_result", "Synthetic fixture completed; no agent invocation, files changed, or tests executed", time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

// RevisePlan replaces only the editable Markdown and approved notes of a still
// unapproved plan. The caller verifies the immutable preview and recomputes
// its fingerprint. The old hash and task version prevent stale imports.
func (s *Store) RevisePlan(ctx context.Context, t domain.Task, oldHash string, p Plan) error {
	if t.State != domain.Ready || p.TaskID != t.ID || p.Approved || p.Hash == "" || p.Markdown == "" {
		return errors.New("only an unapproved ready plan may be edited")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := tx.ExecContext(ctx, "UPDATE plans SET hash=?,markdown=?,notes=? WHERE task_id=? AND hash=? AND approved_at IS NULL AND kind=? AND base_sha=? AND review_required=?", p.Hash, p.Markdown, p.Notes, t.ID, oldHash, p.Kind, p.BaseSHA, p.ReviewRequired)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("plan changed or already approved; refresh")
	}
	r, err = tx.ExecContext(ctx, "UPDATE tasks SET version=version+1 WHERE id=? AND version=? AND state=?", t.ID, t.Version, domain.Ready)
	if err != nil {
		return err
	}
	n, err = r.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("task changed; refresh")
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO events(project_id,task_id,type,payload,created_at) VALUES(?,?,?,?,?)", t.ProjectID, t.ID, "plan_revised", "Markdown notes revised; new approval required", time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return err
	}
	return tx.Commit()
}
