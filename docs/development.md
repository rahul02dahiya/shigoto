# MVP development status

Initial foundation: Go CLI, Bubble Tea dashboard with a persistent command input,
local project switching, explicit configuration files, and schema-versioned
SQLite task/event storage. Draft creation is deliberately not execution.
The original [implementation plan](../plan/README.md) remains the source of
truth for subsequent phases.

## Try the foundation

Use Go 1.24 on Ubuntu (the module's minimum is 1.23). From repository root:

```bash
go mod tidy
go test ./...
go build -o /tmp/shigoto ./cmd/shigoto
cp -r examples /tmp/shigoto-config
# Edit /tmp/shigoto-config/config.toml: uncomment the project example and
# set its root to a real local directory.
/tmp/shigoto -config /tmp/shigoto-config/config.toml doctor
/tmp/shigoto -config /tmp/shigoto-config/config.toml -project demo add '@agent:fake @mode:plan Inspect project'
/tmp/shigoto -config /tmp/shigoto-config/config.toml -project demo list
/tmp/shigoto -config /tmp/shigoto-config/config.toml
```

The example fake agent is only a registered fixture; no paid model or subprocess
is launched. `Ctrl+P` switches project, `Ctrl+N` switches view, `Ctrl+R`
refreshes, Ctrl+Up/Down selects a task, Enter saves a draft, and `Ctrl+C` exits. After selecting a fake-agent draft, type `/plan` to preview the fixture plan, scroll using Ctrl+U/D, then explicitly type `/approve` and `/run-fixture` from Plans; real execution remains disabled. The database uses XDG data
paths by default; override with `-data` for experiments.

## Limitations

The foundation does not dispatch real agents, execute shell commands, create worktrees, commit changes, or send notifications. A read-only GitHub issues command and fixture-only plan/approval lifecycle are available from the CLI. Plans are temporarily stored transactionally in SQLite; an editable private Markdown export/revision flow is still planned.
It does not pretend to support provider capabilities or resume. Those are
incremental milestones, not claims of a complete or production-ready MVP.
Tests cover local project isolation, config strictness, optimistic state
transitions, event persistence and the command composer; GitHub Actions uses
synthetic data only, with read-only workflow permissions.


### Fixture and read-only issue commands

Select the fake agent and plan mode explicitly when adding a draft.
Copy the full task ID from the output, then run `fixture-plan ID`. Review
the Markdown and copy the exact hash. `approve ID HASH` queues only the
fixture; `run-fixture ID HASH` records synthetic completion. No external
AI request, actual repository read, file edit or test execution occurs.
An incompatible or changed config invalidates a fixture approval.

For a configured GitHub project, `-project ID issues [PAGE]` performs only
GET requests with a user-supplied, least-privilege `GITHUB_TOKEN`. It loads
the authenticated user's assigned open issues, filters pull requests, and
prints one page; remote write, import/cache and TUI integration are pending.
No actual GitHub token or authenticated request is used by the tests.

### Execution foundation packages

The scheduler, isolated Git worktree manager and normalized event validator
are exercised by synthetic unit tests. They are not yet wired into live agent
execution: a trusted process adapter, sandbox enforcement, durable run leases,
review and explicit Git approval are still required. Original dirty checkouts
are preserved; no Git remote write is implemented.
