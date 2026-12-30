// Package scheduler coordinates bounded jobs with cancellation. It does not
// authorize jobs; callers must validate and persist approval before submission.
package scheduler

import (
	"context"
	"errors"
	"sync"
)

type Job struct {
	ID, Project string
	Run         func(context.Context) error
}
type Result struct {
	ID, Project string
	Err         error
}
type pending struct {
	Job
	ctx    context.Context
	cancel context.CancelFunc
	result chan Result
}
type Scheduler struct {
	mu                 sync.Mutex
	global, perProject int
	queue              []*pending
	active             map[string]*pending
	counts             map[string]int
	ids                map[string]bool
	closed             bool
}

func New(global, perProject int) (*Scheduler, error) {
	if global < 1 || perProject < 1 || perProject > global {
		return nil, errors.New("invalid concurrency limits")
	}
	return &Scheduler{global: global, perProject: perProject, active: map[string]*pending{}, counts: map[string]int{}, ids: map[string]bool{}}, nil
}
func (s *Scheduler) Submit(parent context.Context, j Job) (<-chan Result, error) {
	if j.ID == "" || j.Project == "" || j.Run == nil {
		return nil, errors.New("incomplete job")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errors.New("scheduler closed")
	}
	if s.ids[j.ID] {
		return nil, errors.New("duplicate job ID")
	}
	ctx, cancel := context.WithCancel(parent)
	p := &pending{Job: j, ctx: ctx, cancel: cancel, result: make(chan Result, 1)}
	s.ids[j.ID] = true
	s.queue = append(s.queue, p)
	s.admit()
	return p.result, nil
}

// admit runs under lock; blocked projects don't prevent unrelated work.
func (s *Scheduler) admit() {
	for !s.closed && len(s.active) < s.global {
		i := -1
		for k, p := range s.queue {
			if s.counts[p.Project] < s.perProject {
				i = k
				break
			}
		}
		if i < 0 {
			return
		}
		p := s.queue[i]
		s.queue = append(s.queue[:i], s.queue[i+1:]...)
		if p.ctx.Err() != nil {
			p.cancel()
			delete(s.ids, p.ID)
			p.result <- Result{p.ID, p.Project, p.ctx.Err()}
			close(p.result)
			continue
		}
		s.active[p.ID] = p
		s.counts[p.Project]++
		go s.run(p)
	}
}
func (s *Scheduler) run(p *pending) {
	err := p.Run(p.ctx)
	if p.ctx.Err() != nil {
		err = p.ctx.Err()
	}
	p.cancel()
	s.mu.Lock()
	delete(s.active, p.ID)
	delete(s.ids, p.ID)
	s.counts[p.Project]--
	p.result <- Result{p.ID, p.Project, err}
	close(p.result)
	s.admit()
	s.mu.Unlock()
}
func (s *Scheduler) Cancel(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.active[id]; ok {
		p.cancel()
		return true
	}
	for i, p := range s.queue {
		if p.ID == id {
			p.cancel()
			s.queue = append(s.queue[:i], s.queue[i+1:]...)
			delete(s.ids, p.ID)
			p.result <- Result{p.ID, p.Project, context.Canceled}
			close(p.result)
			s.admit()
			return true
		}
	}
	return false
}
func (s *Scheduler) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	for _, p := range s.active {
		p.cancel()
	}
	for _, p := range s.queue {
		p.cancel()
		p.result <- Result{p.ID, p.Project, context.Canceled}
		close(p.result)
	}
	s.queue = nil
}
