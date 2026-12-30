//go:build linux

package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/rahul02dahiya/shigoto/internal/domain"
)

type runOwner struct {
	boot, namespace, start string
	pid                    int
}

func procStart(pid int) (string, error) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", err
	}
	// comm can contain spaces and parentheses; the final ')' delimits it.
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		return "", errors.New("invalid process identity")
	}
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 20 {
		return "", errors.New("invalid process identity")
	}
	// Field 22 (starttime), after fields 1 and 2.
	if _, err := strconv.ParseUint(fields[19], 10, 64); err != nil {
		return "", errors.New("invalid process start identity")
	}
	return fields[19], nil
}

func currentRunOwner() (runOwner, error) {
	var o runOwner
	data, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return o, err
	}
	o.boot = strings.TrimSpace(string(data))
	o.namespace, err = os.Readlink("/proc/self/ns/pid")
	if err != nil {
		return o, err
	}
	o.pid = os.Getpid()
	o.start, err = procStart(o.pid)
	if err != nil || o.boot == "" || o.namespace == "" {
		return o, errors.New("unable to establish process lease owner")
	}
	return o, nil
}

// recoverableOwner refuses to assume that an orphan process tree has exited.
// A reboot proves old processes ended. Within a boot, only a dead owner
// before a workspace was allocated is safe (no provider launched yet).
func recoverableOwner(old, now runOwner, workspace string, lookup func(int) (string, error)) error {
	if old.boot == "" || old.namespace == "" || old.pid <= 0 || old.start == "" {
		return errors.New("legacy run lacks verifiable ownership; cannot release automatically")
	}
	if old.boot != now.boot {
		return nil
	}
	if old.namespace != now.namespace {
		return errors.New("run belongs to another PID namespace")
	}
	start, err := lookup(old.pid)
	if err == nil && start == old.start {
		return errors.New("run owner is still live; release refused")
	}
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot prove run owner exited: %w", err)
	}
	if workspace != "" {
		return errors.New("workspace allocated on this boot; orphan subprocesses cannot be excluded; restart this machine before recovery")
	}
	return nil
}

// RecoverProcess requires the exact run ID from show-run, never signals a
// restored PID and never requeues. Preserve the worktree and release only a
// provably inactive run lease.
func (s *Store) RecoverProcess(ctx context.Context, id, runID string) error {
	var old runOwner
	var actual, workspace, state string
	err := s.db.QueryRowContext(ctx, "SELECT run_id,workspace,state,owner_boot,owner_namespace,owner_pid,owner_start FROM runs WHERE task_id=?", id).Scan(&actual, &workspace, &state, &old.boot, &old.namespace, &old.pid, &old.start)
	if err != nil {
		return err
	}
	if actual != runID || state != "running" {
		return errors.New("exact running lease required")
	}
	now, err := currentRunOwner()
	if err != nil {
		return err
	}
	if err = recoverableOwner(old, now, workspace, procStart); err != nil {
		return err
	}
	return s.FinishProcess(ctx, id, runID, domain.Interrupted, -1, 0, "unknown", "", "Manually recovered inactive run; worktree retained, no replay.")
}

// RecoverReview releases a provably inactive review lease without a verdict.
// A review has an allocated working tree from the moment its lease begins, so
// even a dead owner is not sufficient proof on the same boot.
func (s *Store) RecoverReview(ctx context.Context, id, reviewID string) error {
	var old runOwner
	var state string
	err := s.db.QueryRowContext(ctx, "SELECT state,owner_boot,owner_namespace,owner_pid,owner_start FROM reviews WHERE task_id=? AND id=?", id, reviewID).Scan(&state, &old.boot, &old.namespace, &old.pid, &old.start)
	if err != nil {
		return err
	}
	if state != "running" {
		return errors.New("exact running review lease required")
	}
	now, err := currentRunOwner()
	if err != nil {
		return err
	}
	if err = recoverableOwner(old, now, "review worktree", procStart); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q, err := tx.ExecContext(ctx, "UPDATE reviews SET state='interrupted',verdict='',error='Manually recovered inactive review; no verdict or replay.' WHERE id=? AND task_id=? AND state='running'", reviewID, id)
	if err != nil {
		return err
	}
	n, err := q.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("review run lease changed")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE tasks SET review_state='pending',version=version+1 WHERE id=?", id); err != nil {
		return err
	}
	if err = event(ctx, tx, id, "review_interrupted", "Recovered inactive review; new review approval required"); err != nil {
		return err
	}
	return tx.Commit()
}
