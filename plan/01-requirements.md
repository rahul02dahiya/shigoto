# Product requirements

Shigoto is a local-first keyboard-driven work orchestrator on Ubuntu. It coordinates existing AI agent CLIs and compatible adapters, provides durable planning and visibility, and lets the human choose what work to execute. Core is Go, Bubble Tea, Lip Gloss/Bubbles, SQLite and Git. No dependency on a single AI model vendor.

## Confirmed MVP requirements

- Multiple projects/workspaces simultaneously. Each has tasks, plans, context, isolated worktrees and run history; switching views must not cancel other projects' active agents. Global dashboard and per-project views; global and per-project concurrency caps.
- GitHub first integration: read assigned issues/current status, recent activity, linked commit/PR references; local manual tasks through command bar without creating remote tickets. Include source adapter interface for future providers. Distinguish local work state from tracker state. Never change issue status, comment or push just because selected.
- Persistent bottom command input on every screen, autocomplete @agent:<id> and @mode:<id>; send small requests directly and inspect chosen project/agent/mode. Primary AI from first registered enabled config (or explicit equivalent config) suggests decomposition, agent, model and effort (low/medium/high where supported) for each task. User chooses tasks and approves assignments; recommendation not automatic execution.
- Main config references provider-specific config paths; each agent has own file. Register new compatible agent with config rather than changing orchestrator. Native available modes from agent capability data; custom mode configs listed and selected separately. Built-ins planning, coding, shell; custom modes attach instructions and permitted tools. Unsupported capability clearly disabled. No claim any arbitrary CLI works without compatible protocol.
- Plan Markdown per task, questions answered, revision + approval before execution that changes state. Local history, observed logs, artifacts/test evidence and resume or interrupted recovery.
- Parallel independent work with isolated Git worktrees; explicit user approval for dispatch, task scope, target agent; review optional via task prompt/selection. If required, independent different agent reviews coding output, never coding agent self-review. If no compatible different agent available, release coder slot and mark review pending.
- Commit only when explicitly requested by user's prompt or subsequent approval. Otherwise task completes with preserved local changes, status "Completed · Uncommitted" and message. Don't hold agent process/slot waiting for git approval. Ubuntu desktop notification best-effort, durable TUI fallback; later commit action. Push/merge/publication separate explicit scope, never inferred from issue description or agent output.
- Local-first state and logs; no cloud server, no automatic recurring job, no mandatory paid AI provider. External provider usage governed by user's own configured credentials/limits, not free by default. 
- Readable TUI, no fabricated progress percentages; status, task IDs, current action, completed steps, tests, blocked reasons. User can cancel, inspect/run history, resume if supported. Pause only when adapter can genuinely pause; otherwise offer cancel/restart.

## Non-goals for MVP

Automatic task assignment, auto push/merge, provider-specific API dependence, custom model training, remote/mobile dashboard, web server, background daemon required for all tasks, arbitrary plugin marketplace, automatic command execution based on remote text, treating provider prompt as effective security sandbox. No task started by this planning commit.
