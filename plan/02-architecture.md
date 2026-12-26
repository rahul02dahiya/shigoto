# Architecture and Go package boundaries

```text
Bubble Tea TUI / headless CLI (same application service)
         | intents, subscriptions
Application service (task use cases, approval checks)
         |
Orchestrator --> scheduler --> worker/executor --> AgentAdapter / ShellRunner
    |               |              |                protocol/events
    |               |         WorkspaceManager (git worktree)
    |               +--> Review / Git action runner
    +--> Storage (SQLite event + state transactions)
    +--> Project / Integration adapters (GitHub, local)
    +--> Notification service (Ubuntu desktop, durable TUI fallback)
```

Go modular monolith; no mandatory remote service. Initial process contains CLI/TUI, scheduler goroutines and repo/DB handles. Multiple projects remain active while viewing another; application exit behavior explicit (wait/cancel/checkpoint, no assumption processes survive). Ubuntu-first process groups, cancellation and notifications; future OS support behind interfaces. Use context.Context, bounded channels, structured events, no blocking subprocess/DB calls in Bubble Tea Update/View. Background work issues messages to TUI. Serialize DB writes through service/transaction layer; WAL and busy timeout, lock single orchestrator writer to avoid double dispatch. Use DB as canonical state; views are projections.

## Suggested layout

```text
cmd/shigoto/main.go
internal/
  app/        commands, use cases, event subscriptions
  config/     strict TOML load, references, validation, safe diff
  domain/     Project/Task/Plan/Run/Mode/Approval/Event models
  store/      SQLite schema/migrations, queries, transactions
  projects/   registry, discover repo, per-project state
  integrations/github/ read-only work discovery
  agents/     adapter interfaces, process adapter, provider-specific parsers
  modes/      resolve built-in/native/custom mode capabilities
  planner/    plan drafts/questions/recommendations
  scheduler/ DAG validation, queue, admission, worker lifecycle
  workspace/  git isolation, status, diff, artifact handling
  executor/   process group, stdout/stderr streams, permissions
  review/     independent reviewer and findings
  gitops/     scoped commit/push/merge approval handlers
  notify/     notify-send/DBus best effort and local attention inbox
  tui/        views, composer, autocomplete, keybindings, resize
  cli/        config check, doctor, list/run/resume commands
testdata/     synthetic repos, fake agents, event fixtures only
plan/         these design documents
docs/         wireframes
```

Use Go interfaces between packages and dependency injection for fake adapters/store/clock/notifications. Core domain not importing Bubble Tea, external CLI SDKs or GitHub HTTP details. Choose pinned stable library versions at implementation after verifying Go/Ubuntu compatibility. SQL driver choice (pure Go vs CGO) open; prefer pure Go SQLite distribution unless verified performance/support needs CGO. No real tokens or work data in source/test fixtures.

## Key interfaces (illustrative signatures)

```go
type AgentAdapter interface {
    Probe(ctx context.Context, cfg AgentConfig) (Capabilities, error)
    Start(ctx context.Context, req RunRequest) (RunHandle, error)
    Resume(ctx context.Context, req ResumeRequest) (RunHandle, error)
}
type RunHandle interface {
    Events() <-chan RunEvent
    Wait(ctx context.Context) (RunResult, error)
    Cancel(ctx context.Context) error
}
type Integration interface {
    ListAssigned(ctx context.Context, project Project, cursor string) (IssuePage, error)
    GetIssue(ctx context.Context, ref ExternalRef) (Issue, error)
}
type WorkspaceManager interface {
    Prepare(ctx context.Context, task Task) (Workspace, error)
    Inspect(ctx context.Context, ws Workspace) (ChangeSummary, error)
}
```

Capabilities advertise plan/code/shell/review/read-only constraints, models, effort levels, structured events, resume/pause support and cancellation. Unsupported functions return typed Unavailable, never simulate support. Agent output is data; only application service/authorized user can dispatch, mutate approvals, execute git side effects.
