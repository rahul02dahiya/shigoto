//go:build linux

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rahul02dahiya/shigoto/internal/agents"
	"github.com/rahul02dahiya/shigoto/internal/domain"
	"github.com/rahul02dahiya/shigoto/internal/notify"
	"github.com/rahul02dahiya/shigoto/internal/store"
	"github.com/rahul02dahiya/shigoto/internal/workspace"
)

func hashData(data any) (string, error) {
	b, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func (s Service) retained(ctx context.Context, id string) (domain.Task, store.Plan, workspace.Worktree, error) {
	t, err := s.Store.Get(ctx, id)
	if err != nil {
		return t, store.Plan{}, workspace.Worktree{}, err
	}
	p, err := s.Store.Plan(ctx, id)
	if err != nil {
		return t, p, workspace.Worktree{}, err
	}
	if t.State != domain.Completed || t.GitState != "uncommitted" || p.Kind != "offline-process" {
		return t, p, workspace.Worktree{}, errors.New("completed uncommitted process task required")
	}
	project, ok := s.Config.Project(t.ProjectID)
	if !ok {
		return t, p, workspace.Worktree{}, errors.New("project not configured")
	}
	r, err := s.Store.GetRun(ctx, id)
	if err != nil {
		return t, p, workspace.Worktree{}, err
	}
	ws, err := workspace.Reopen(ctx, project.Root, r.Workspace, r.Branch, p.BaseSHA)
	return t, p, ws, err
}
func (s Service) reviewer(t domain.Task, p store.Plan, id string) (processSelection, error) {
	var sel processSelection
	var ok bool
	if id == "" || id == t.Agent {
		return sel, errors.New("coding agent cannot review its own work")
	}
	sel.project, ok = s.Config.Project(t.ProjectID)
	if !ok {
		return sel, errors.New("project not configured")
	}
	sel.agent, ok = s.Config.Agent(id)
	if !ok || !sel.agent.Enabled || sel.agent.Adapter != "process-jsonl-v1" || sel.agent.PromptTransport != "stdin-json" || sel.agent.OutputProtocol != "shigoto-jsonl-v1" {
		return sel, errors.New("independent reviewer unavailable")
	}
	sel.mode, ok = s.Config.Mode("review")
	if !ok || sel.mode.WritesWorkspace || !sel.mode.RequiresApproval || sel.mode.InstructionsFile != "" || !s.Config.Compatible(id, "review") {
		return sel, errors.New("independent read-only review mode unavailable")
	}
	if !agents.OfflineEnvAllowed(sel.agent.EnvAllow) || !agents.CleanArgs(sel.agent.Args) {
		return sel, errors.New("review wrapper cannot access credential environment")
	}
	var err error
	sel.wrapper, sel.digest, err = hashExecutable(sel.agent.Command)
	if err != nil {
		return sel, err
	}
	_, rest, ok := strings.Cut(p.Markdown, "\nSHA256: ")
	if !ok {
		return sel, errors.New("original coding wrapper fingerprint unavailable")
	}
	coderHash, _, ok := strings.Cut(rest, "\n")
	if !ok || len(coderHash) != 64 {
		return sel, errors.New("original coding wrapper fingerprint invalid")
	}
	if coderHash == sel.digest {
		return sel, errors.New("reviewer must use a distinct wrapper, not the coding executable")
	}
	return sel, nil
}
func reviewHash(t domain.Task, p store.Plan, ws workspace.Worktree, r store.Review, sel processSelection) (string, error) {
	return hashData([]any{t.ID, p.Hash, ws.Path, ws.Branch, ws.BaseSHA, r.Reviewer, r.SnapshotHash, r.Markdown, sel.project, sel.agent, sel.mode, sel.wrapper, sel.digest})
}
func changeManifest(snapshot workspace.Snapshot) (string, error) {
	data, err := json.MarshalIndent(snapshot.Changes, "", "  ")
	if err != nil {
		return "", err
	}
	if len(data) > 50*1024 {
		return "", errors.New("change manifest exceeds review limit; split task")
	}
	return string(data), nil
}
func (s Service) ReviewPlan(ctx context.Context, id, reviewer string) (store.Review, error) {
	t, p, ws, err := s.retained(ctx, id)
	if err != nil {
		return store.Review{}, err
	}
	if err = s.Store.RequestReview(ctx, id); err != nil {
		return store.Review{}, err
	}
	sel, err := s.reviewer(t, p, reviewer)
	if err != nil {
		return store.Review{}, err
	}
	snapshot, err := workspace.Inspect(ctx, ws)
	if err != nil {
		return store.Review{}, err
	}
	if len(snapshot.Changes) == 0 {
		return store.Review{}, errors.New("no worktree changes to review")
	}
	manifest, err := changeManifest(snapshot)
	if err != nil {
		return store.Review{}, err
	}
	if _, err = workspace.ReviewPatch(ctx, ws, snapshot.Hash); err != nil {
		return store.Review{}, err
	}
	markdown := fmt.Sprintf("# Independent offline review preview\n\nTask: %s\nCoder: %s\nReviewer: %s\nWrapper SHA256: %s\nBase: %s\nSnapshot: %s\n\nOnly the retained workspace is mounted read-only; no network, credentials, commit or edits are permitted. Reviewer must report explicit approve or changes_requested verdict.\n\n%s\n", id, t.Agent, reviewer, sel.digest, ws.BaseSHA, snapshot.Hash, manifest)
	r := store.Review{TaskID: id, Reviewer: reviewer, SnapshotHash: snapshot.Hash, Markdown: markdown}
	r.Hash, err = reviewHash(t, p, ws, r, sel)
	if err != nil {
		return r, err
	}
	return s.Store.CreateReview(ctx, r)
}
func (s Service) checkReview(ctx context.Context, id, hash string) (store.Review, workspace.Worktree, processSelection, domain.Task, error) {
	t, p, ws, err := s.retained(ctx, id)
	if err != nil {
		return store.Review{}, ws, processSelection{}, t, err
	}
	r, err := s.Store.Review(ctx, id)
	if err != nil {
		return r, ws, processSelection{}, t, err
	}
	sel, err := s.reviewer(t, p, r.Reviewer)
	if err != nil {
		return r, ws, sel, t, err
	}
	expected, err := reviewHash(t, p, ws, r, sel)
	if err != nil {
		return r, ws, sel, t, err
	}
	snap, err := workspace.Inspect(ctx, ws)
	if err != nil {
		return r, ws, sel, t, err
	}
	if expected != r.Hash || hash != r.Hash || snap.Hash != r.SnapshotHash {
		return r, ws, sel, t, errors.New("review scope or reviewed content changed; create new preview")
	}
	return r, ws, sel, t, nil
}
func (s Service) ApproveReview(ctx context.Context, id, hash string) error {
	r, _, _, _, err := s.checkReview(ctx, id, hash)
	if err != nil {
		return err
	}
	return s.Store.ApproveReview(ctx, r)
}
func (s Service) RunReview(ctx context.Context, id, hash string, timeout time.Duration) error {
	r, ws, sel, t, err := s.checkReview(ctx, id, hash)
	if err != nil {
		return err
	}
	if r.State != "approved" {
		return errors.New("explicit review approval required")
	}
	if timeout <= 0 || timeout > 30*time.Minute {
		return errors.New("invalid review timeout")
	}
	if _, err = agents.VerifySandbox(); err != nil {
		return err
	}
	snapshot, err := workspace.Inspect(ctx, ws)
	if err != nil {
		return err
	}
	manifest, err := changeManifest(snapshot)
	if err != nil {
		return err
	}
	patch, err := workspace.ReviewPatch(ctx, ws, r.SnapshotHash)
	if err != nil {
		return err
	}
	if err = s.Store.StartReview(ctx, r, s.Config.Main.MaxParallel, s.Config.Main.MaxPerProject); err != nil {
		return err
	}
	req := agents.Request{SchemaVersion: 1, RunID: r.ID, ProjectID: t.ProjectID, TaskID: id, ModeID: "review", ApprovedPlanHash: hash, Prompt: t.Instruction, Review: &agents.ReviewContext{BaseSHA: ws.BaseSHA, SnapshotHash: r.SnapshotHash, Manifest: manifest, Patch: patch}}
	result, runErr := agents.RunOffline(ctx, req, ws.Path, sel.wrapper, sel.agent.Args, false, timeout)
	finalCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	after, inspectErr := workspace.Inspect(finalCtx, ws)
	if inspectErr != nil || after.Hash != r.SnapshotHash {
		runErr = errors.Join(runErr, errors.New("review snapshot changed; verdict invalid"))
	}
	if runErr == nil && result.ReviewVerdict == "" {
		runErr = errors.New("reviewer returned no explicit verdict; review remains pending")
	}
	failure := ""
	if runErr != nil {
		failure = agents.SafeLog(runErr.Error(), nil)
		if len(failure) > 4096 {
			failure = failure[:4096]
		}
	}
	saveErr := s.Store.FinishReview(finalCtx, r, result.ReviewVerdict, result.Logs, failure)
	return errors.Join(runErr, saveErr)
}
func commitHash(t domain.Task, p store.Plan, ws workspace.Worktree, c store.CommitApproval) (string, error) {
	return hashData([]any{t.ID, p.Hash, ws.Path, ws.Branch, ws.BaseSHA, c.SnapshotHash, c.Message})
}
func (s Service) CommitPreview(ctx context.Context, id, message string) (store.CommitApproval, workspace.Snapshot, error) {
	t, p, ws, err := s.retained(ctx, id)
	if err != nil {
		return store.CommitApproval{}, workspace.Snapshot{}, err
	}
	if strings.TrimSpace(message) == "" || len(message) > 2000 || strings.ContainsRune(message, 0) {
		return store.CommitApproval{}, workspace.Snapshot{}, errors.New("invalid commit message")
	}
	snap, err := workspace.Inspect(ctx, ws)
	if err != nil {
		return store.CommitApproval{}, snap, err
	}
	if len(snap.Changes) == 0 {
		return store.CommitApproval{}, snap, errors.New("no uncommitted changes")
	}
	c := store.CommitApproval{TaskID: id, SnapshotHash: snap.Hash, Message: message}
	c.Hash, err = commitHash(t, p, ws, c)
	if err != nil {
		return c, snap, err
	}
	c, err = s.Store.CreateCommitApproval(ctx, c)
	return c, snap, err
}
func (s Service) CommitLocal(ctx context.Context, id, hash string) (string, error) {
	t, p, ws, err := s.retained(ctx, id)
	if err != nil {
		return "", err
	}
	c, err := s.Store.CommitApproval(ctx, id)
	if err != nil {
		return "", err
	}
	expected, err := commitHash(t, p, ws, c)
	if err != nil {
		return "", err
	}
	snap, err := workspace.Inspect(ctx, ws)
	if err != nil {
		return "", err
	}
	if c.State != "proposed" || hash != c.Hash || expected != c.Hash || snap.Hash != c.SnapshotHash {
		return "", errors.New("commit approval stale; create new preview")
	}
	if err = s.Store.StartCommit(ctx, c); err != nil {
		return "", err
	}
	sha, commitErr := workspace.LocalCommit(ctx, ws, c.SnapshotHash, c.Message)
	finalCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	saveErr := s.Store.FinishCommit(finalCtx, c, sha, commitErr == nil)
	return sha, errors.Join(commitErr, saveErr)
}
func (s Service) recordCompletionNotice(ctx context.Context, id string) error {
	t, err := s.Store.Get(ctx, id)
	if err != nil {
		return err
	}
	outcome := notify.Send(ctx, s.Config.Main.Notifications, string(t.State), t.GitState, t.ReviewState)
	return s.Store.RecordNotice(ctx, id, outcome)
}
