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
refreshes, Ctrl+Up/Down selects a task, Enter saves a draft, and `Ctrl+C` exits. After selecting a fake-agent draft, type `/plan` to preview the fixture plan, scroll using Ctrl+U/D, then explicitly type `/approve` and `/run-fixture` from Plans; this TUI fixture path does not execute a real provider. Native provider execution is currently available through explicit CLI commands, not TUI dispatch. The database uses XDG data
paths by default; override with `-data` for experiments.

## Limitations

The fixture and offline process paths do not dispatch networked agents. Native Codex, Claude, Antigravity and legacy Gemini CLI adapters are separately available as an explicit opt-in (see below). Shell-mode commands and push/merge are not implemented. Local commits are available only via a separate content-bound approval; local Ubuntu desktop notifications are best effort. The approved offline process CLI can create retained Git worktrees and run a compatible local wrapper under bubblewrap. A read-only GitHub issues command and fixture-only plan/approval lifecycle are available from the CLI. Plans are temporarily stored transactionally in SQLite; an editable private Markdown export/revision flow is still planned.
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
are exercised by synthetic unit tests. The approved offline process CLI uses the worktree manager, bounded process runner, durable run lease and event validator. The standalone scheduler is not yet wired into a persistent background dispatcher; CLI dispatch enforces database concurrency ceilings. Native networked CLI adapters are available below; durable background scheduling remains required. Independent offline review and explicit local commit are available below. Original dirty checkouts
are preserved; no Git remote write is implemented.

### Approved offline process adapters (Ubuntu-only)

For a deterministic example, add examples/agents/offline.toml and examples/modes/code.toml to the trusted config lists; set the absolute command to examples/wrappers/offline_fixture.py, make it executable, and enable it. This wrapper is a protocol demonstration, not an AI.

Install bubblewrap using your distribution's trusted package manager separately
if needed. Configure an explicitly trusted executable implementing stdin JSON
and stdout JSONL v1, with adapter = "process-jsonl-v1", prompt_transport =
"stdin-json", output_protocol = "shigoto-jsonl-v1", empty env_allow, and
compatible read-only or code mode requiring approval. No network, host home
or credentials are exposed. Custom instruction files and shell mode are disabled on this offline path; native networked provider CLIs use the separate opt-in adapter described below. The wrapper may run within the workspace, but only code mode can
write it. The Git indirection file is protected and host Git metadata is not
mounted. Repositories with configured external Git filters are refused.

1. Add a draft with an explicit adapter/mode.
2. `process-plan ID BASE_SHA [--review]` (full commit SHA) creates a preview bound
   to the project, base, mode, wrapper path/content hash and config.
3. Review, then `approve ID HASH`.
4. For this offline configuration, `run-process ID HASH` invokes only the approved offline wrapper. The
   `-timeout` global flag (before command) controls foreground timeout;
   Ctrl+C cancels the owned subprocess group. No unsafe fallback.
5. `show-run ID` shows observed exit code, event count, capped logs, error
   and retained workspace. Real test success is not inferred from JSONL.

A crash leaves a durable running record and consumes capacity rather than
being silently replayed. Use --review to retain an explicit review-pending state after successful execution until a distinct reviewer is explicitly chosen and approved. Manual interrupted recovery and release are not yet
implemented. No automatic commit, push or merge is implemented, even if the prompt requests it. The process runner uses synthetic subprocess tests; actual bubblewrap
launch requires a compatible host. No real provider or credentials were tested.

### Verification and remaining provider work

Standard Ubuntu GitHub CI compiles, vets and tests the module and exercises
CLI and pseudo-terminal launch using synthetic projects. Controlled child
process fixtures test actual subprocess exit, timeout, cancellation, malformed
JSONL, and bounded logs. The host-dependent bubblewrap integration test runs
only if the trusted package and user namespaces permit it; otherwise it
reports a skip and the execution path stays fail-closed. Named Codex, Claude, Antigravity and legacy Gemini native CLI integrations are available below; their live authentication and paid/remote requests have not been verified.

For additional direct HTTP API integrations, implement documented version-specific provider adapters with explicit model, reasoning effort, permission and network capabilities, scoped credential storage and an approved egress broker/allowlist. Do not expose arbitrary environment secrets or share unrestricted network with a generic wrapper. Test against controlled mock endpoints before requesting actual account access. Native CLI integration instead delegates network and session authentication to the installed vendor CLI and requires explicit trust. Networked independent reviewer execution, Markdown editing, durable scheduled dispatch/cancellation
from TUI, and crash recovery remain next milestones.

### Distinct reviewer, uncommitted completion and later local commit

The coding process always releases its slot after successful execution. Changed
files remain in a retained worktree and its task reports Completed · Uncommitted.
If requested, review stays Pending until a distinct compatible reviewer is
chosen. An unavailable reviewer, same agent/wrapper, missing verdict or stale
snapshot never becomes approved.

For the deterministic local demonstration, add examples/agents/offline-reviewer.toml
and examples/modes/review.toml to the trusted configuration lists and set the
absolute executable path to examples/wrappers/offline_review_fixture.py (enable
only if desired). It verifies the deterministic fixture, not general AI code.
A real compatible reviewer must return a terminal completed event with
`payload.reviewVerdict` equal to `approve` or `changes_requested`. The request's
review field carries base SHA, exact snapshot hash, changed-file manifest and
tracked patch. Untracked file contents are available inside the read-only
worktree. No provider credentials or network.

1. Run `review-plan ID REVIEWER_ID` after a completed uncommitted coding task.
2. Review the exact preview; `review-approve ID HASH`, then `run-review ID HASH`.
3. Use `show-review ID` to inspect the actual reported verdict and logs. A
   changed workspace invalidates that verdict; review can be re-requested.
4. Run `commit-preview ID "message"`; inspect the retained worktree diff and
   approved file manifest. Requested review must be accepted for the same exact
   snapshot; no hidden approval or automatic commit.
5. Run `commit-local ID HASH` to explicitly authorize staging only the previewed
   paths, verifying immutable staged tree/blob bytes and applying one local parent-bound commit with compare-and-swap. Git normalization that changes reviewed bytes is refused. A stale hash, staged files already
   present, external filters, suspicious credentials paths, or changed branch
   fail closed. Set Git repository-local user.name and user.email yourself.
   Git hooks and signing are disabled for this scoped action; never push/merge.
6. `show-run ID` reports git/review status and desktop notification outcome.
   Set notifications=true for optional Ubuntu notify-send; an unavailable
   desktop does not block completion, and the durable event records fallback.

The TUI displays completed/uncommitted/reviewed/review-pending/committed-local
state. Actual independent review and commit approvals use the explicit CLI
commands. A controlled synthetic end-to-end test exercises the two different
wrappers, approval hashes, metadata protection, original dirty checkout,
review staleness and resulting verified local commit. No external provider
was invoked.

### Native CLI adapters (Arch/Linux, explicit opt-in)

Register examples/agents/codex.toml, claude.toml, agy.toml or gemini.toml in agent_files
and the plan/code modes in mode_files. Install and sign in to each vendor's
official CLI yourself. Set command to its actual absolute executable
(`command -v codex`, etc.), enabled=true and native_trust=true. The native
process is a trusted, networked CLI using its own permission enforcement,
not the offline bubblewrap sandbox. Review provider local settings/plugins,
managed policies, repository instructions and login before enabling.
Never enable for untrusted configuration or use privilege bypass flags.

Default auth_mode="session" passes normal HOME/XDG/keyring environment,
not provider API keys. For auth_mode="api_key", export only the matching
provider key in your shell: CODEX_API_KEY (preferred) or OPENAI_API_KEY
(fallback) for Codex, ANTHROPIC_API_KEY for Claude, GEMINI_API_KEY for Antigravity or legacy Gemini.
Codex receives only CODEX_API_KEY for that child invocation, as documented
by OpenAI; Shigoto does not switch your stored CLI login. The key is not
stored in config, plan or DB. Both authentication modes invoke the installed
vendor CLI, not an independent HTTP/model API client. Provider-specific
account selection, access and prior key approval still apply. Shigoto does
not independently verify billing identity; confirm the intended account and
quota before running. See https://developers.openai.com/codex/noninteractive/.
Gemini headless session support
depends on installed version/account, and Google is transitioning CLI access;
see https://geminicli.com/docs/get-started/authentication/.
Set model to an actual available model or leave it empty for the provider
default. No secret or arbitrary argument interpolation.

Native execution is CLI-command-only at this stage; the TUI can show task state but does not dispatch native runs. Use the existing add, process-plan, approve and run-process commands with an
explicit @agent:codex (or claude/agy/gemini) and @mode:plan/code. The plan binds
the exact executable hash, configured provider, auth mode and model. Native
execution sends user-approved context to the chosen provider, may consume
quota or incur charges, and opens only a retained worktree as cwd. Codex
uses read-only/workspace-write; Claude uses plan/acceptEdits with limited
file tools and no MCP; legacy Gemini uses plan/auto_edit and sandbox. Antigravity uses plan/accept-edits with sandbox and request-review. These are
provider-controlled constraints, not an independently verified full host
sandbox. No automatic approval bypass or provider fallback. Output captures
only structured final responses, not raw tool events or stderr. Missing
completion/errors fail closed. Native review execution is not yet wired;
an offline independent reviewer remains available.

Official references:
- https://developers.openai.com/codex/cli
- https://code.claude.com/docs/en/cli-reference
- https://geminicli.com/docs/cli/headless/
- https://geminicli.com/docs/cli/sandbox/

Only controlled fake executables and parser fixtures are used in CI.
No actual signed-in CLI or paid API request was used by development tests.

#### Google Antigravity CLI (`agy`)

For a consumer Google account, use the separate agy agent rather than the
legacy Gemini CLI: Google transitioned consumer access to Antigravity CLI on
June 18, 2026. Keep the gemini example for accounts and API access that still
support that CLI. Official migration announcement:
https://developers.googleblog.com/an-important-update-transitioning-gemini-cli-to-antigravity-cli/

Use an installed current `agy` executable and your existing cached Google
session. Check `agy login --status` locally; if needed, authenticate interactively
yourself. For optional API-key mode, the adapter passes GEMINI_API_KEY and
sets modelProvider=gemini using a per-run settings override, not by editing
your profile. Session mode sets the default provider and does not forward keys.
Review account, billing, provider configuration, plugins and allow/deny rules
before enabling native trust. Do not use broadly permissive existing settings.
The adapter requests sandbox mode, an embedded server instead of reusing a
running shared server, plan/accept-edits, request-review, and disables slash
command expansion; it never uses blanket permission bypass. If the provider
sandbox is unavailable the flag is not sufficient to establish OS isolation.
Provider sandbox behavior and existing settings still require local validation.

Prompts are one JSON user event via stdin; exactly one terminal SUCCESS result
is required after a request-review init in the approved worktree. Tool errors,
wrong workspace, unexpected event sequence, or any nonblank stderr cause failure
because the CLI can report a soft-denied tool on stderr even while exiting 0.
This deliberately rejects benign diagnostics too, until verified on a real
supported local CLI. Raw tool events and stderr are not persisted. The fixture
checks session/key separation, fixed mode flags, JSON input, success and
failure cases, but no signed-in provider was called.

Official references:
- https://antigravity.google/docs/cli/headless/
- https://antigravity.google/docs/cli/reference/
- https://antigravity.google/docs/install/?tab=cli
- https://antigravity.google/docs/permissions/
