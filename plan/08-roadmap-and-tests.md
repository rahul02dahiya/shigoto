# Implementation roadmap and acceptance gates

Start on a separate code feature branch. Do not overwrite design docs or copy existing orchestration projects wholesale. Use Go tests and synthetic sample repo. Implement each phase end-to-end, verify before claiming next. Treat this plan as contracts, not shipped features.

| Phase | Engineering tasks | Definition of done |
| --- | --- | --- |
| 0 | Initialize Go module/cmd, lint/test workflow, pinned dependencies, Ubuntu install/doctor, MIT notices; fake in-memory data | `go test ./...`, basic TUI launch on Ubuntu, test fixture only |
| 1 | Domain types/state transitions, SQLite migrations/repos/events/tasks/projects/plan files, XDG path/lock; config load and validation | db restart/recovery + independent projects, no secrets, strict errors |
| 2 | Bubble Tea shell and Home/Issues/Detail, persistent composer and project picker; fake data, responsive/focus/empty/error states | use keyboard to switch projects/view, always-visible command bar, no accidental task running |
| 3 | Main config/per-agent/per-mode TOML, compatible fake/process protocol, native mode/capability probe, autocomplete, local manual task + fake run | two distinct fake agents, custom mode config add with no core code change, capability mismatch blocks |
| 4 | Read-only GitHub adapter and cache/status/error/pagination/rate limit, issue-to-local-task; primary-agent plan + questions/recommendations with user edits, approval hash | source context not instructions, no remote writes; missing answer/changed plan blocks execution; manual agent/model/effort override |
| 5 | Scheduler concurrency across projects, DAG dependencies, unique worktree leases, execution lifecycle, stdout/stderr normalized events, cancel timeout/retry interrupted recovery | run two independent synthetic tasks in different projects, switch views, cancel, restart, preserve diff; no active slot leak |
| 6 | Native CLI adapters (start with available documented providers), official version checks, fixtures, supported model/effort/modes; enforce actual permission restrictions | real optional provider smoke only with user's approved credits; unsupported modes and unknown protocol correctly disabled |
| 7 | Independent optional review (different agent), scoped local commit policy and attention, later commit action, notifications | coder completes without commit, slot released, notification unavailable still TUI, later explicit commit works; review distinct and stale hash rejection |
| 8 | Integration hardening, audit logs, docs, packaging/install Ubuntu; release checks | regression tests all phases, fake-run E2E, actual optional provider evidence, no real private data or unapproved external writes |

## Detailed test plan

- Config: absolute/relative path, schema mismatch, missing/disabled primary, duplicate IDs, unknown native mode/model/effort, arbitrary command injection fixture, paths outside allowed workspace, config changed during run.
- TUI: persistent composer at 60/80/120+ columns, keyboard focus and text input, mention completion, quoted literal at-sign, stale project selection, no remote write via search, empty/error/approval modal.
- Storage: migrations, DB transaction event and state, duplicate dispatch race, state version conflicts, process crash, restart, WAL/lock behavior, plan hash invalidated by revision, logs redaction/retention.
- Scheduler: global/per-project caps, dependencies and cycle refusal, multi-project switching with active worker, cancellation process tree, stdout/stderr high volume, timeout, partial malformed JSONL, unknown exit, slot release after completion/pending review.
- Provider contract: probe missing executable/credentials; compatible wrapper config alone; no fake resume/token usage; model/effort filtering; plain log fallback; test pause/interrupt only supported capability. Document adapter CLI version compatibility.
- Git/workspace: dirty user checkout untouched, base SHA, distinct worktrees, same-file review diff hash stale, scoped staging, no default commit/push, task completion uncommitted, explicit later commit, remote/branch mismatch prevents push, no force cleanup. Synthetic repos only.
- Review: coding agent != reviewing agent, reviewer read-only and no external writes, no second agent -> pending not approved, task slot freed, report findings precisely.
- Notifications: notify-send absent, DBus failure, headless/opt-out, durable TUI attention, no sensitive data in toast, no task stuck for approval.
- Security: malicious issue text or model output trying shell/redirect/exfiltrate/commit not authorized; untrusted repo config doesn't auto-run; check secrets never logs; effective least privilege, explicit approvals.

## Implementation handoff prompt

"Read plan/README.md and every linked file, plus docs/tui-wireframes.md. Implement the next incomplete roadmap phase only, honoring the latest stakeholder decisions. Use synthetic fixtures; work in an isolated development branch, preserve current code/data. Run and report actual tests, note unsupported or unverified provider capabilities. Don't assume CLI syntax: inspect official versioned docs or installed help before adapter implementation. Do not commit unless my task instruction authorizes it, and do not push/merge without distinct permission. Ask only when a decision or safe capability genuinely blocks work."

No automatic install, provider signup or paid usage during planning. Keep scope Ubuntu first.
