//go:build linux

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/agents"
	"github.com/rahul02dahiya/shigoto/internal/config"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/store"
	"github.com/rahul02dahiya/shigoto/internal/workspace"
)

type processSelection struct {
	project config.Project
	agent   config.Agent
	mode    config.Mode
	wrapper string
	digest  string
}

func hashExecutable(path string) (canonical, digest string, err error) {
	if !filepath.IsAbs(path) {
		return "", "", errors.New("process wrapper command must be absolute")
	}
	canonical, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", err
	}
	f, err := os.Open(canonical)
	if err != nil {
		return "", "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 || info.Mode().Perm()&0022 != 0 || info.Size() > 128<<20 {
		return "", "", errors.New("invalid executable wrapper")
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", "", err
	}
	return canonical, hex.EncodeToString(h.Sum(nil)), nil
}
func (s Service) processSelection(t domain.Task) (processSelection, error) {
	var sel processSelection
	var ok bool
	sel.project, ok = s.Config.Project(t.ProjectID)
	if !ok {
		return sel, errors.New("project no longer configured")
	}
	sel.agent, ok = s.Config.Agent(t.Agent)
	if !ok || !sel.agent.Enabled || (sel.agent.Adapter != "native-cli-v1" && (sel.agent.Adapter != "process-jsonl-v1" || sel.agent.PromptTransport != "stdin-json" || sel.agent.OutputProtocol != "shigoto-jsonl-v1")) {
		return sel, errors.New("explicit compatible process-jsonl-v1 agent required")
	}
	if sel.agent.Adapter == "native-cli-v1" {
		if _, err := agents.NativeArgs(sel.agent, false); err != nil {
			return sel, err
		}
	} else if !agents.OfflineEnvAllowed(sel.agent.EnvAllow) || !agents.CleanArgs(sel.agent.Args) {
		return sel, errors.New("offline wrapper cannot access credential environment; invalid args")
	}
	sel.mode, ok = s.Config.Mode(t.Mode)
	if !ok || !s.Config.Compatible(t.Agent, t.Mode) {
		return sel, errors.New("explicit compatible mode required")
	}
	if !sel.mode.RequiresApproval {
		return sel, errors.New("process mode must require approval")
	}
	if sel.mode.ID == "shell" || sel.mode.ID == "review" {
		return sel, errors.New("shell and independent-review process dispatch not implemented")
	}
	if sel.mode.WritesWorkspace && sel.mode.ID != "code" {
		return sel, errors.New("write-capability supported only for explicitly selected code mode")
	}
	// Custom instructions would need a separate approved protocol field.
	if sel.mode.InstructionsFile != "" {
		return sel, errors.New("custom instruction file dispatch is not supported yet")
	}
	var err error
	sel.wrapper, sel.digest, err = hashExecutable(sel.agent.Command)
	return sel, err
}
func processHash(t domain.Task, p store.Plan, sel processSelection) (string, error) {
	if _, err := immutablePreview(p); err != nil {
		return "", err
	}
	b, err := json.Marshal([]any{t.ID, t.Instruction, sel.project, sel.agent, sel.mode, sel.wrapper, sel.digest, p.Kind, p.BaseSHA, p.Markdown, p.ReviewRequired})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func (s Service) ProcessPlan(ctx context.Context, id, baseSHA string, review bool) (store.Plan, error) {
	t, err := s.Store.Get(ctx, id)
	if err != nil {
		return store.Plan{}, err
	}
	sel, err := s.processSelection(t)
	if err != nil {
		return store.Plan{}, err
	}
	if err = workspace.VerifyBase(ctx, sel.project.Root, baseSHA); err != nil {
		return store.Plan{}, err
	}
	mode := "read-only"
	if sel.mode.WritesWorkspace {
		mode = "workspace writes allowed"
	}
	markdown := fmt.Sprintf("# Offline process execution preview\n\nProject: %s\nExact base: %s\nAgent: %s\nWrapper: %s\nSHA256: %s\nMode: %s (%s)\n\n## User instruction\n%s\n\n## Authorized scope\nRun the explicitly registered wrapper in a retained isolated Git worktree with bubblewrap. Network disabled; no host credentials, shell execution feature, commit, push, merge, independent review or external provider access. Real tests are not inferred from adapter output. If sandbox is unavailable, do not launch.\n", t.ProjectID, baseSHA, t.Agent, sel.wrapper, sel.digest, t.Mode, mode, t.Instruction)
	if sel.agent.Adapter == "native-cli-v1" {
		markdown = fmt.Sprintf("# Native CLI execution preview\n\nProject: %s\nExact base: %s\nAgent: %s\nWrapper: %s\nSHA256: %s\nMode: %s (%s)\nProvider: %s\nAuth: %s\nModel: %s\n\nUser instruction: %s\n\nExplicit opt-in: provider CLI uses network and installed login or named API-key environment; usage may cost money. Provider-native permissions, not offline bubblewrap, apply. No Shigoto automatic commit/push. Only run trusted configured CLI, settings and repository.\n", t.ProjectID, baseSHA, t.Agent, sel.wrapper, sel.digest, t.Mode, mode, sel.agent.Provider, sel.agent.AuthMode, sel.agent.Model, t.Instruction)
	}
	if review {
		markdown += "\n## Review requested\nIndependent review will remain pending until a distinct reviewer is explicitly selected and approved.\n"
	}
	p := store.Plan{TaskID: id, Kind: "offline-process", BaseSHA: baseSHA, Markdown: markdown, ReviewRequired: review}
	p.Hash, err = processHash(t, p, sel)
	if err != nil {
		return p, err
	}
	return p, s.Store.SaveDraftPlan(ctx, t, p)
}
func (s Service) checkProcess(ctx context.Context, id, hash string) (domain.Task, store.Plan, processSelection, error) {
	t, err := s.Store.Get(ctx, id)
	if err != nil {
		return t, store.Plan{}, processSelection{}, err
	}
	p, err := s.Store.Plan(ctx, id)
	if err != nil {
		return t, p, processSelection{}, err
	}
	sel, err := s.processSelection(t)
	if err != nil {
		return t, p, sel, err
	}
	expected, err := processHash(t, p, sel)
	if err != nil {
		return t, p, sel, err
	}
	if p.Kind != "offline-process" || hash != p.Hash || hash != expected {
		return t, p, sel, errors.New("process plan, wrapper or config changed; approval invalid")
	}
	return t, p, sel, nil
}
func (s Service) ApproveProcess(ctx context.Context, id, hash string) error {
	t, _, _, err := s.checkProcess(ctx, id, hash)
	if err != nil {
		return err
	}
	return s.Store.Approve(ctx, t, hash)
}

// RunProcess is explicitly invoked only after a matching plan was approved.
// Direct CLI, owned TUI tasks and the explicit worker share this path.
func (s Service) RunProcess(ctx context.Context, id, hash, leaseRoot string, timeout time.Duration) error {
	t, p, sel, err := s.checkProcess(ctx, id, hash)
	if err != nil {
		return err
	}
	if !p.Approved || t.State != domain.Queued {
		return errors.New("approve the exact process preview before dispatch")
	}
	if timeout <= 0 || timeout > 30*time.Minute {
		return errors.New("process timeout must be between 1ns and 30m")
	}
	if sel.agent.Adapter != "native-cli-v1" {
		if _, err = agents.VerifySandbox(); err != nil {
			return err
		}
	}
	if err = workspace.VerifyBase(ctx, sel.project.Root, p.BaseSHA); err != nil {
		return err
	}
	leaseRoot, err = filepath.Abs(leaseRoot)
	if err != nil {
		return err
	}
	runID, err := s.Store.StartProcess(ctx, t, hash, s.Config.Main.MaxParallel, s.Config.Main.MaxPerProject)
	if err != nil {
		return err
	}
	// Finalization remains possible if the caller cancels.
	finish := func(state domain.State, result agents.Result, gitState string, failure error) error {
		finalCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		desc := ""
		if failure != nil {
			desc = agents.SafeLog(failure.Error(), nil)
			if len(desc) > 4096 {
				desc = desc[:4096]
			}
		}
		saveErr := s.Store.FinishProcess(finalCtx, t.ID, runID, state, result.ExitCode, result.EventCount, gitState, result.Logs, desc)
		if saveErr != nil {
			return errors.Join(failure, saveErr)
		}
		return errors.Join(failure, s.recordCompletionNotice(finalCtx, t.ID))
	}
	if err = s.Store.RecordWorkspace(ctx, t.ID, runID, filepath.Join(leaseRoot, runID), "shigoto/"+runID); err != nil {
		return finish(domain.Failed, agents.Result{ExitCode: -1}, "unknown", err)
	}
	ws, err := workspace.Prepare(ctx, sel.project.Root, leaseRoot, runID, p.BaseSHA)
	if err != nil {
		return finish(domain.Failed, agents.Result{ExitCode: -1}, "unknown", err)
	}
	progressCtx := agents.WithProgress(ctx, func(p agents.Progress) {
		saveCtx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		// Auxiliary evidence must never prevent execution or override final state.
		_ = s.Store.RecordProgress(saveCtx, t.ID, runID, p.EventCount, p.Logs)
	})
	prompt := approvedInstruction(t.Instruction, p)
	request := agents.Request{SchemaVersion: 1, RunID: runID, ProjectID: t.ProjectID, TaskID: t.ID, Prompt: prompt, ApprovedPlanHash: p.Hash, ModeID: t.Mode}
	var result agents.Result
	var runErr error
	if sel.agent.Adapter == "native-cli-v1" {
		result, runErr = agents.RunNative(progressCtx, sel.agent, sel.wrapper, ws.Path, prompt, sel.mode.WritesWorkspace, timeout)
	} else {
		result, runErr = agents.RunOffline(progressCtx, request, ws.Path, sel.wrapper, sel.agent.Args, sel.mode.WritesWorkspace, timeout)
	}
	inspectCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	status, inspectErr := workspace.Status(inspectCtx, ws)
	gitState := "none"
	if status != "" {
		gitState = "uncommitted"
	}
	if inspectErr != nil {
		gitState = "unknown"
	}
	finalErr := errors.Join(runErr, inspectErr)
	state := domain.Completed
	if finalErr != nil {
		state = domain.Failed
	}
	if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		state = domain.Cancelled
	}
	return finish(state, result, gitState, finalErr)
}
