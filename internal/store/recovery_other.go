//go:build !linux

package store

import (
	"context"
	"errors"
)

type runOwner struct {
	boot, namespace, start string
	pid                    int
}

func currentRunOwner() (runOwner, error) {
	return runOwner{}, errors.New("run lease ownership verification requires Linux")
}

func (s *Store) RecoverProcess(ctx context.Context, id, runID string) error {
	return errors.New("run recovery requires Linux")
}

func (s *Store) RecoverReview(ctx context.Context, id, reviewID string) error {
	return errors.New("review recovery requires Linux")
}
