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

The foundation does not dispatch networked agents, execute shell-mode commands, commit changes, or send notifications. The approved offline process CLI can create retained Git worktrees and run a compatible local wrapper under bubblewrap. A read-only GitHub issues command and fixture-only plan/approval lifecycle are available from the CLI. Plans are temporarily stored transactionally in SQLite; an editable private Markdown export/revision flow is still planned.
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
are exercised by synthetic unit tests. The approved offline process CLI uses the worktree manager, bounded process runner, durable run lease and event validator. The standalone scheduler is not yet wired into a persistent background dispatcher; CLI dispatch enforces database concurrency ceilings. Networked providers, independent review and explicit Git approval remain required. Original dirty checkouts
are preserved; no Git remote write is implemented.

### Approved offline process adapters (Ubuntu-only)

For a deterministic example, add examples/agents/offline.toml and examples/modes/code.toml to the trusted config lists; set the absolute command to examples/wrappers/offline_fixture.py, make it executable, and enable it. This wrapper is a protocol demonstration, not an AI.

Install bubblewrap using your distribution's trusted package manager separately
if needed. Configure an explicitly trusted executable implementing stdin JSON
and stdout JSONL v1, with adapter = "process-jsonl-v1", prompt_transport =
"stdin-json", output_protocol = "shigoto-jsonl-v1", empty env_allow, and
compatible read-only or code mode requiring approval. No network, host home
or credentials are exposed. Custom instruction files, shell mode and review
dispatch are disabled; native networked provider CLIs require future verified
adapters. The wrapper may run within the workspace, but only code mode can
write it. The Git indirection file is protected and host Git metadata is not
mounted. Repositories with configured external Git filters are refused.

1. Add a draft with an explicit adapter/mode.
2. `process-plan ID BASE_SHA [--review]` (full commit SHA) creates a preview bound
   to the project, base, mode, wrapper path/content hash and config.
3. Review, then `approve ID HASH`.
4. `run-process ID HASH` invokes only the approved offline wrapper. The
   `-timeout` global flag (before command) controls foreground timeout;
   Ctrl+C cancels the owned subprocess group. No unsafe fallback.
5. `show-run ID` shows observed exit code, event count, capped logs, error
   and retained workspace. Real test success is not inferred from JSONL.

A crash leaves a durable running record and consumes capacity rather than
being silently replayed. Use --review to retain an explicit review-pending state after successful execution; no reviewer or approval is fabricated. Manual interrupted recovery and release are not yet
implemented. No commit/push/merge is implemented, even if the prompt requests
it. The process runner uses synthetic subprocess tests; actual bubblewrap
launch requires a compatible host. No real provider or credentials were tested.

### Verification and remaining provider work

Standard Ubuntu GitHub CI compiles, vets and tests the module and exercises
CLI and pseudo-terminal launch using synthetic projects. Controlled child
process fixtures test actual subprocess exit, timeout, cancellation, malformed
JSONL, and bounded logs. The host-dependent bubblewrap integration test runs
only if the trusted package and user namespaces permit it; otherwise it
reports a skip and the execution path stays fail-closed. A named paid/remote
provider is not yet integrated.

For real remote AI, add a documented version-specific provider adapter with
explicit model, reasoning effort, permission and network capabilities. Use
scoped credential storage and an approved egress broker/allowlist; never
expose arbitrary environment secrets or simply share unrestricted network with
a generic wrapper. Test against a controlled mock endpoint before requesting
actual account access. Independent reviewer execution, explicit scoped
commit controls, Markdown editing, durable scheduled dispatch/cancellation
from TUI, and crash recovery remain next milestones.
