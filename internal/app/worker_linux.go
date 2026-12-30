//go:build linux

package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/scheduler"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

// Work dispatches previously approved process tasks, only while explicitly
// invoked. The durable DB lease is authoritative even across workers. Failed
// validation is reported once; starting a new worker is an explicit retry.
func (s Service) Work(ctx context.Context, leaseRoot string, timeout time.Duration, notify func(string)) error {
	if timeout <= 0 || timeout > 30*time.Minute {
		return errors.New("invalid process timeout")
	}
	sc, err := scheduler.New(s.Config.Main.MaxParallel, s.Config.Main.MaxPerProject)
	if err != nil {
		return err
	}
	defer sc.Close()
	pending := map[string]<-chan scheduler.Result{}
	blocked := map[string]string{}
	projects := map[string]string{}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	emit := func(v string) {
		if notify != nil {
			notify(v)
		}
	}
	for {
		for id, ch := range pending {
			select {
			case r := <-ch:
				delete(pending, id)
				delete(projects, id)
				if r.Err != nil && !errors.Is(r.Err, store.ErrConcurrencyLimit) {
					blocked[id] = "blocked"
					emit(fmt.Sprintf("%s: dispatch failed; inspect task; retry requires explicit worker restart", id))
				} else if r.Err == nil {
					emit(id + ": process finished")
				}
			default:
			}
		}
		if ctx.Err() != nil {
			sc.Close()
			for _, ch := range pending {
				<-ch
			}
			return nil
		}
		jobs, e := s.Store.ApprovedJobs(ctx)
		if e != nil {
			sc.Close()
			for _, ch := range pending {
				<-ch
			}
			if ctx.Err() != nil {
				return nil
			}
			return e
		}
		for _, j := range jobs {
			if len(pending) >= s.Config.Main.MaxParallel {
				break
			}
			if _, ok := pending[j.ID]; ok || blocked[j.ID] != "" {
				continue
			}
			count := 0
			for _, project := range projects {
				if project == j.Project {
					count++
				}
			}
			if count >= s.Config.Main.MaxPerProject {
				continue
			}
			j := j
			ch, e := sc.Submit(ctx, scheduler.Job{ID: j.ID, Project: j.Project, Run: func(runCtx context.Context) error { return s.RunProcess(runCtx, j.ID, j.Hash, leaseRoot, timeout) }})
			if e != nil {
				return e
			}
			pending[j.ID] = ch
			projects[j.ID] = j.Project
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}
