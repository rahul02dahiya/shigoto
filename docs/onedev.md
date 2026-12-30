# OneDev issues through a trusted local tod bridge (Linux)

This integration does not implement the remote OneDev API or assume your installed
`tod` CLI's command syntax. It uses an explicitly trusted local executable that
adapts the installed CLI's verified read-only listing operation. The executable
may be `tod` itself **only if** its installed version implements the contract
below; otherwise use a small local wrapper. Do not include credentials, remote
endpoints, issue data, or private repository names in public code or examples.

Add to your private Shigoto configuration:

```toml
[[projects]]
id = "example"
root = "/absolute/path/to/local/project"
source = "onedev"  # alias: "tod"
repo = "team/project"
tod_command = "/absolute/path/to/trusted-read-only-tod-bridge"
tod_trust = true
default_branch = "main"
```

The bridge must be a regular executable with no group/other write bits (0755 is
appropriate). Shigoto invokes it directly, with no shell interpolation:

```text
issues --project team/project --page 1 --format json
```

The bridge must list only assigned open issues for the authenticated local
account and the requested project/page, with at most 50 records. Print a JSON
array to stdout using this schema:

```json
[
  {
    "number": 1,
    "title": "Example synthetic issue",
    "state": "open",
    "html_url": "https://example.invalid/issues/1"
  }
]
```

No mutation, login prompts, Git commands, arbitrary user-controlled subcommands,
or secrets in arguments/output. A bridge may use the existing local tod session
via HOME/XDG config; it receives a limited environment, not arbitrary API
tokens. Shigoto enforces bounded output and a 15-second deadline, kills its
owned process group on cancellation, and does not display raw stderr. The
trusted bridge itself must be audited locally: Shigoto cannot prove its remote
operations are read-only. Use only a least-privilege existing account.

## Local validation

Inspect the actual installed binary's help first to verify a read-only issue
listing command and JSON shape; do not assume the bridge argv matches tod's
native flags. Configure the executable locally only after this check.

Run a disposable smoke test with a synthetic executable that returns the JSON
above for the expected argv, `chmod 0755` it, and configure a disposable local
project with that path. Then:

```bash
shigoto -config /path/to/disposable/config.toml doctor
shigoto -config /path/to/disposable/config.toml -data /path/to/disposable/data -project example issues 1
```

This command only lists issues; it does not automatically create tasks, dispatch
agents or write issues. Test fixtures do not connect to OneDev. Actual
installation, authentication, issue scoping, and command/JSON mapping are
local acceptance checks.
