# Shigoto — low-level implementation plan

26 December 2026. Planning only; the repository remains pre-alpha. This plan builds on [project vision](../README.md) and [14 TUI wireframes](../docs/tui-wireframes.md), with latest stakeholder decisions taking precedence (persistent command bar, project switcher, modes, review and commit policy). Implementation target is Ubuntu first. No application code/build/deployment in this commit.

## Implementation entry point

Read these files in order, then implement one roadmap phase at a time on a feature branch, using fake adapters and synthetic repo fixtures before real providers or external writes. Ask only for blocking decisions; do not invent features, permission grants or provider flags. Do not claim an agent is supported until its capability/contract tests pass.

- [01-requirements.md](01-requirements.md) — confirmed product decisions, MVP boundaries.
- [02-architecture.md](02-architecture.md) — Go packages, service boundaries, process/runtime.
- [03-config-and-adapters.md](03-config-and-adapters.md) — main config, per-agent and mode files, protocol/capabilities.
- [04-storage-and-state.md](04-storage-and-state.md) — SQLite schema, state machines, durable events/approvals.
- [05-task-execution.md](05-task-execution.md) — planning, recommendations, manual assignment, scheduling/worktrees, cancellation and review.
- [06-tui-and-commands.md](06-tui-and-commands.md) — screens, persistent composer, mentions, key handling.
- [07-git-and-security.md](07-git-and-security.md) — approval gates, commit/push, workspace isolation and secrets.
- [08-roadmap-and-tests.md](08-roadmap-and-tests.md) — implementation checkpoints with completion criteria.
- [09-stakeholder-decisions.md](09-stakeholder-decisions.md) — latest conversation decisions and remaining engineering choices.

**Scope:** provider-neutral independently implemented orchestration, not a fork or a new AI model. The first integration is GitHub, manual local work also supported. Existing README and designs stay unchanged; use newer decisions here where designs conflict.
