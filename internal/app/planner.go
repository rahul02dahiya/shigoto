package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

func (s Service) fixtureFingerprint(t domain.Task, markdown string) (string, error) {
	p, ok := s.Config.Project(t.ProjectID)
	if !ok {
		return "", errors.New("project no longer configured")
	}
	a, ok := s.Config.Agent(t.Agent)
	if !ok || !a.Enabled || a.Adapter != "fake" {
		return "", errors.New("only explicitly selected fake fixture agent is supported")
	}
	m, ok := s.Config.Mode(t.Mode)
	if !ok || m.WritesWorkspace || !s.Config.Compatible(t.Agent, t.Mode) {
		return "", errors.New("fixture requires compatible read-only mode")
	}
	var instructions []byte
	if m.InstructionsFile != "" {
		var err error
		instructions, err = os.ReadFile(m.InstructionsFile)
		if err != nil {
			return "", err
		}
	}
	b, err := json.Marshal([]any{t.ID, t.Instruction, p, a, m, string(instructions), markdown})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func (s Service) FixturePlan(ctx context.Context, id string) (store.Plan, error) {
	t, err := s.Store.Get(ctx, id)
	if err != nil {
		return store.Plan{}, err
	}
	markdown := fmt.Sprintf("# Synthetic fixture plan\n\nProject: %s\nAgent: %s\nMode: %s\n\n## User instruction (data only)\n\n%s\n\n## Scope\n\nExercise local planning and approval only. This fixture does not run an AI model, read repository contents, edit files, or contact any service.\n\n## Acceptance\n\nExact approval hash required; fixture lifecycle recorded without external effects.\n", t.ProjectID, t.Agent, t.Mode, t.Instruction)
	hash, err := s.fixtureFingerprint(t, markdown)
	if err != nil {
		return store.Plan{}, err
	}
	p := store.Plan{TaskID: id, Hash: hash, Markdown: markdown, Kind: "fixture"}
	return p, s.Store.SaveDraftPlan(ctx, t, p)
}
func (s Service) checkPlan(ctx context.Context, id, hash string) (domain.Task, error) {
	t, err := s.Store.Get(ctx, id)
	if err != nil {
		return t, err
	}
	p, err := s.Store.Plan(ctx, id)
	if err != nil {
		return t, err
	}
	actual, err := s.fixtureFingerprint(t, p.Markdown)
	if err != nil {
		return t, err
	}
	if p.Kind != "fixture" || hash != actual || hash != p.Hash {
		return t, errors.New("plan or config changed; approval invalid")
	}
	return t, nil
}
func (s Service) ApproveFixture(ctx context.Context, id, hash string) error {
	t, err := s.checkPlan(ctx, id, hash)
	if err != nil {
		return err
	}
	return s.Store.Approve(ctx, t, hash)
}
func (s Service) RunFixture(ctx context.Context, id, hash string) error {
	t, err := s.checkPlan(ctx, id, hash)
	if err != nil {
		return err
	}
	return s.Store.CompleteFixture(ctx, t, hash)
}
