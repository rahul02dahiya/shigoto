// Package domain defines local work and durable lifecycle states.
package domain

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

type Project struct {
	ID, Name, Root, Source, Repo, DefaultBranch string
}

type State string

const (
	Draft        State = "draft"
	Planning     State = "planning"
	NeedsAnswers State = "needs_answers"
	Ready        State = "ready_for_approval"
	Queued       State = "queued"
	Running      State = "running"
	Completed    State = "completed"
	Failed       State = "failed"
	Cancelled    State = "cancelled"
	Interrupted  State = "interrupted"
)

type Task struct {
	ID, ProjectID, Instruction, Agent, Mode string
	State                                   State
	GitState, ReviewState                   string
	Version                                 int
	CreatedAt                               time.Time
}

func ID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func CanTransition(from, to State) bool {
	switch from {
	case Draft:
		return to == Planning || to == Cancelled
	case Planning:
		return to == NeedsAnswers || to == Ready || to == Failed || to == Interrupted || to == Cancelled
	case NeedsAnswers:
		return to == Planning || to == Ready || to == Cancelled
	case Ready:
		return to == Queued || to == Planning || to == Cancelled
	case Queued:
		return to == Running || to == Cancelled || to == Interrupted
	case Running:
		return to == Completed || to == Failed || to == Cancelled || to == Interrupted
	case Interrupted, Failed:
		return to == Planning || to == Cancelled
	}
	return false
}
func ValidateTransition(from, to State) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("invalid task transition %s -> %s", from, to)
	}
	return nil
}
