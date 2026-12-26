package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
)

type Service struct {
	Config config.Config
	Store  *store.Store
}
type Request struct{ Agent, Mode, Instruction string }

// Parse preserves the body verbatim, and consumes only leading recognized mentions.
func Parse(input string) (Request, error) {
	var r Request
	input = strings.TrimSpace(input)
	for strings.HasPrefix(input, "@") {
		if strings.HasPrefix(input, "@@") {
			input = input[1:]
			break
		}
		token, rest, found := strings.Cut(input, " ")
		key, value, ok := strings.Cut(token, ":")
		if !ok || value == "" {
			return r, fmt.Errorf("invalid mention %s", token)
		}
		switch key {
		case "@agent":
			if r.Agent != "" {
				return r, errors.New("duplicate @agent")
			}
			r.Agent = value
		case "@mode":
			if r.Mode != "" {
				return r, errors.New("duplicate @mode")
			}
			r.Mode = value
		default:
			return r, fmt.Errorf("unknown mention %s", key)
		}
		if !found {
			input = ""
			break
		}
		input = strings.TrimLeft(rest, " \t")
	}
	r.Instruction = input
	if strings.TrimSpace(input) == "" {
		return r, errors.New("task instruction is required")
	}
	return r, nil
}

// CreateDraft never executes a process or assigns an implicit agent.
func (s Service) CreateDraft(ctx context.Context, project, input string) (domain.Task, error) {
	var empty domain.Task
	if _, ok := s.Config.Project(project); !ok {
		return empty, errors.New("select a configured project")
	}
	r, err := Parse(input)
	if err != nil {
		return empty, err
	}
	if r.Agent != "" {
		a, ok := s.Config.Agent(r.Agent)
		if !ok || !a.Enabled {
			return empty, fmt.Errorf("agent %q unavailable", r.Agent)
		}
	}
	if r.Mode != "" {
		if _, ok := s.Config.Mode(r.Mode); !ok {
			return empty, fmt.Errorf("unknown mode %q", r.Mode)
		}
	}
	if r.Agent != "" && r.Mode != "" && !s.Config.Compatible(r.Agent, r.Mode) {
		return empty, errors.New("agent/mode mismatch")
	}
	return s.Store.Create(ctx, domain.Task{ProjectID: project, Instruction: r.Instruction, Agent: r.Agent, Mode: r.Mode})
}
func (s Service) RegisterProjects(ctx context.Context) error {
	for _, p := range s.Config.Main.Projects {
		if err := s.Store.Register(ctx, domain.Project{ID: p.ID, Name: p.ID, Root: p.Root, Source: p.Source, Repo: p.Repo, DefaultBranch: p.DefaultBranch}); err != nil {
			return err
		}
	}
	return nil
}
