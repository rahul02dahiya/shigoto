// Package store owns durable SQLite task state and its transactional event log.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/domain"
	_ "modernc.org/sqlite"
)

type Store struct{ db *sql.DB }

func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	// Pre-create database privately before SQLite opens it. An existing
	// unexpected/symlinked or group-readable DB is never silently reused.
	if info, statErr := os.Lstat(path); statErr == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return nil, errors.New("database must be a regular private file (0600)")
		}
	} else if !os.IsNotExist(statErr) {
		return nil, statErr
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	if err = s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Store) Close() error { return s.db.Close() }
func (s *Store) migrate(ctx context.Context) error {
	for _, q := range []string{"PRAGMA foreign_keys=ON", "PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000"} {
		if _, err := s.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var v int
	if err = tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return err
	}
	if v > 6 {
		return fmt.Errorf("unsupported database schema %d", v)
	}
	if v == 0 {
		for _, q := range []string{
			`CREATE TABLE projects (id TEXT PRIMARY KEY, name TEXT NOT NULL, root TEXT NOT NULL UNIQUE, source TEXT NOT NULL, repo TEXT NOT NULL, base_ref TEXT NOT NULL)`,
			`CREATE TABLE tasks (id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id), instruction TEXT NOT NULL, agent TEXT NOT NULL, mode TEXT NOT NULL, state TEXT NOT NULL, git_state TEXT NOT NULL, review_state TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL)`,
			`CREATE INDEX tasks_project ON tasks(project_id,created_at DESC)`,
			`CREATE TABLE events (seq INTEGER PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id), task_id TEXT NOT NULL REFERENCES tasks(id), type TEXT NOT NULL, payload TEXT NOT NULL, created_at TEXT NOT NULL)`,
			`CREATE INDEX events_project ON events(project_id,seq)`,
			"PRAGMA user_version=1",
		} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	if v < 2 {
		for _, q := range []string{
			`CREATE TABLE plans (task_id TEXT PRIMARY KEY REFERENCES tasks(id), hash TEXT NOT NULL, markdown TEXT NOT NULL, created_at TEXT NOT NULL, approved_at TEXT)`,
			"PRAGMA user_version=2",
		} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	if v < 3 {
		for _, q := range []string{
			"ALTER TABLE plans ADD COLUMN kind TEXT NOT NULL DEFAULT 'fixture'",
			"ALTER TABLE plans ADD COLUMN base_sha TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE plans ADD COLUMN review_required INTEGER NOT NULL DEFAULT 0 CHECK(review_required IN (0,1))",
			`CREATE TABLE runs (task_id TEXT PRIMARY KEY REFERENCES tasks(id), run_id TEXT NOT NULL UNIQUE, workspace TEXT NOT NULL DEFAULT '', branch TEXT NOT NULL DEFAULT '', state TEXT NOT NULL, started_at TEXT NOT NULL, finished_at TEXT, exit_code INTEGER, event_count INTEGER NOT NULL DEFAULT 0, logs TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '')`,
			"PRAGMA user_version=3",
		} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	if v < 4 {
		for _, q := range []string{
			`CREATE TABLE reviews (id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id), reviewer TEXT NOT NULL, hash TEXT NOT NULL, snapshot_hash TEXT NOT NULL, markdown TEXT NOT NULL, state TEXT NOT NULL, verdict TEXT NOT NULL DEFAULT '', logs TEXT NOT NULL DEFAULT '', error TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
			`CREATE INDEX reviews_task ON reviews(task_id,created_at)`,
			`CREATE TABLE commit_approvals (id TEXT PRIMARY KEY, task_id TEXT NOT NULL REFERENCES tasks(id), hash TEXT NOT NULL, snapshot_hash TEXT NOT NULL, message TEXT NOT NULL, state TEXT NOT NULL, sha TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
			`CREATE INDEX commits_task ON commit_approvals(task_id,created_at)`,
			"PRAGMA user_version=4",
		} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	if v < 5 {
		for _, q := range []string{
			"ALTER TABLE plans ADD COLUMN notes TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE runs ADD COLUMN owner_boot TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE runs ADD COLUMN owner_namespace TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE runs ADD COLUMN owner_pid INTEGER NOT NULL DEFAULT 0",
			"ALTER TABLE runs ADD COLUMN owner_start TEXT NOT NULL DEFAULT ''",
			"PRAGMA user_version=5",
		} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	if v < 6 {
		for _, q := range []string{
			"ALTER TABLE reviews ADD COLUMN owner_boot TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE reviews ADD COLUMN owner_namespace TEXT NOT NULL DEFAULT ''",
			"ALTER TABLE reviews ADD COLUMN owner_pid INTEGER NOT NULL DEFAULT 0",
			"ALTER TABLE reviews ADD COLUMN owner_start TEXT NOT NULL DEFAULT ''",
			"PRAGMA user_version=6",
		} {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
func (s *Store) Register(ctx context.Context, p domain.Project) error {
	res, err := s.db.ExecContext(ctx, `INSERT INTO projects(id,name,root,source,repo,base_ref) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,source=excluded.source,repo=excluded.repo,base_ref=excluded.base_ref WHERE projects.root=excluded.root`, p.ID, p.Name, p.Root, p.Source, p.Repo, p.DefaultBranch)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("project root changed; use a new project ID")
	}
	return nil
}
func (s *Store) Create(ctx context.Context, t domain.Task) (domain.Task, error) {
	var err error
	t.ID, err = domain.ID()
	if err != nil {
		return t, err
	}
	t.State = domain.Draft
	t.GitState = "none"
	t.ReviewState = "not_requested"
	t.Version = 1
	t.CreatedAt = time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO tasks VALUES(?,?,?,?,?,?,?,?,?,?)`, t.ID, t.ProjectID, t.Instruction, t.Agent, t.Mode, t.State, t.GitState, t.ReviewState, t.Version, t.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return t, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO events(project_id,task_id,type,payload,created_at) VALUES(?,?,?,?,?)`, t.ProjectID, t.ID, "task_created", "draft", t.CreatedAt.Format(time.RFC3339Nano))
	if err != nil {
		return t, err
	}
	return t, tx.Commit()
}
func (s *Store) Transition(ctx context.Context, id string, version int, to domain.State) error {
	if to == domain.Queued || to == domain.Running || to == domain.Completed {
		return errors.New("execution transitions require bound approval")
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var project string
	var from domain.State
	var observed int
	if err = tx.QueryRowContext(ctx, "SELECT project_id,state,version FROM tasks WHERE id=?", id).Scan(&project, &from, &observed); err != nil {
		return err
	}
	if observed != version {
		return errors.New("task changed; refresh before retry")
	}
	if err = domain.ValidateTransition(from, to); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "UPDATE tasks SET state=?,version=version+1 WHERE id=? AND version=?", to, id, version)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("concurrent update")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO events(project_id,task_id,type,payload,created_at) VALUES(?,?,?,?,?)", project, id, "state_changed", string(from)+" -> "+string(to), time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}
func (s *Store) List(ctx context.Context, project string) ([]domain.Task, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,project_id,instruction,agent,mode,state,git_state,review_state,version,created_at FROM tasks WHERE (?='' OR project_id=?) ORDER BY created_at DESC LIMIT 100`, project, project)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.Task
	for rows.Next() {
		var t domain.Task
		var created string
		if err = rows.Scan(&t.ID, &t.ProjectID, &t.Instruction, &t.Agent, &t.Mode, &t.State, &t.GitState, &t.ReviewState, &t.Version, &created); err != nil {
			return nil, err
		}
		t.CreatedAt, err = time.Parse(time.RFC3339Nano, created)
		if err != nil {
			return nil, err
		}
		result = append(result, t)
	}
	return result, rows.Err()
}
