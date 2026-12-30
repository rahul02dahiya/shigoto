package store

import (
	"context"
	"errors"
)

// RecordProgress updates only an exact active lease. Terminal evidence remains
// authoritative; stale asynchronous writes cannot resurrect completed work.
func (s *Store) RecordProgress(ctx context.Context, id, runID string, eventCount int, logs string) error {
	if id == "" || runID == "" || eventCount < 0 || len(logs) > 64*1024 {
		return errors.New("invalid run progress")
	}
	result, err := s.db.ExecContext(ctx, "UPDATE runs SET event_count=?,logs=? WHERE task_id=? AND run_id=? AND state='running' AND event_count<=?", eventCount, logs, id, runID, eventCount)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errors.New("active run lease or progress changed")
	}
	return nil
}
