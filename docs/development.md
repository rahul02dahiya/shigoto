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
refreshes, Enter saves a draft, and `Ctrl+C` exits. The database uses XDG data
paths by default; override with `-data` for experiments.

## Limitations

The initial code does not dispatch agents, read GitHub, generate plans, execute
shell commands, create worktrees, approve or commit changes, or send notifications.
It does not pretend to support provider capabilities or resume. Those are
incremental milestones, not claims of a complete or production-ready MVP.
Tests cover local project isolation, config strictness, optimistic state
transitions, event persistence and the command composer; GitHub Actions uses
synthetic data only, with read-only workflow permissions.

