package store

import (
	"context"
	"errors"
)

var ErrConcurrencyLimit = errors.New("process concurrency limit reached; task remains queued")

type ApprovedJob struct{ ID, Project, Hash string }

// ApprovedJobs is a durable queue view; only exact approved process plans are
// eligible. RunProcess still revalidates the hash and takes the atomic lease.
func (s *Store) ApprovedJobs(ctx context.Context) ([]ApprovedJob, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT t.id,t.project_id,p.hash FROM tasks t JOIN plans p ON p.task_id=t.id WHERE t.state='queued' AND p.kind='offline-process' AND p.approved_at IS NOT NULL ORDER BY t.created_at,t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []ApprovedJob
	for rows.Next() {
		var j ApprovedJob
		if err := rows.Scan(&j.ID, &j.Project, &j.Hash); err != nil {
			return nil, err
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}
