# Config and agent/mode adapters

## Files and trust

Use TOML for readability (proposal), strict schema version. User config in XDG_CONFIG_HOME/shigoto/config.toml (default ~/.config/shigoto/config.toml), per-agent and mode files referenced explicitly from main config. Resolve relative to declaring file directory, not current project. Validate each file, uniqueness, safe paths, exact command argv, capabilities; no recursively loading arbitrary repository configs or executing discovered files. Changes reload after preview; running jobs keep frozen config hash/snapshot, do not mutate in-flight. Main config may list project paths; no private absolute paths in public repo defaults.

```toml
schema_version = 1
primary_agent = "codex"
agent_files = ["agents/codex.toml", "agents/claude.toml", "agents/custom.toml"]
mode_files = ["modes/plan.toml", "modes/code.toml", "modes/shell.toml", "modes/research.toml"]
max_parallel = 3
max_per_project = 2
notifications = true

[[projects]]
id = "demo"
root = "/path/to/local/repo"
source = "github"
repo = "example/demo"
default_branch = "main"
```

If primary not explicit, first enabled registered agent is primary per stakeholder. Fail friendly if missing executable/credentials; show unavailable, don't silently substitute. Use local trusted provider sign-in or environment variable *names* (never raw tokens) via approved auth mechanisms. Avoid storing passwords/tokens in TOML/SQLite/logs. Provider CLI authentication is performed out-of-band, not scraped by Shigoto.

## Per-agent config

```toml
# agents/custom.toml (illustrative compatible adapter; not an existing binary)
schema_version = 1
id = "custom"
enabled = true
adapter = "process-jsonl-v1"
command = "/path/to/trusted/adapter"
args = ["run"]
prompt_transport = "stdin-json"
output_protocol = "shigoto-jsonl-v1"
supported_modes = ["plan", "code", "review"]
models = ["model-a", "model-b"]
reasoning_efforts = ["low", "medium", "high"]
supports_resume = false
supports_pause = false
env_allow = ["CUSTOM_API_KEY"]
```

Provider-specific native modes, model names and effort mappings come from documented CLI capability probe or checked config. Config templates for Codex, Claude Code and other CLIs must use their installed versions' official documented flags and parsing; these are not claimed working yet. No shell string interpolation, pass args individually (exec.CommandContext). Only known placeholders from typed values, never concatenate prompt into shell command; use stdin/file protocol (private temp with cleanup) where possible. Shell mode separately user-authorized. Disable unsupported native mode/effort, don't drop requested settings quietly. 
- Built-in process-jsonl adapter can connect any trusted compatible wrapper implementing contract below via config only.
- Native provider adapters optionally translate native output into common events. Plain text adapter can expose logs and observed exit code but not invent token counts, resume IDs or edits. If tool-specific mode enforcement impossible, restrict execution or require explicit safe alternative. Generic config cannot guarantee support for arbitrary undocumented CLIs.

## Modes

```toml
# modes/plan.toml
schema_version = 1
id = "plan"
label = "Plan"
instructions_file = "instructions/plan.md"
capabilities = ["read", "plan"]
writes_workspace = false
requires_approval = true
```

Built-ins plan (analysis/read-only), code (approved worktree edits/test), shell (explicit command, safety check), review (different read-only agent). Custom modes user-owned config/instructions paths, label, required capability, tool allowlist, default model/effort optional. Agent selection shows native modes and compatible custom modes with provenance; distinguish same label using stable IDs. Native mode translates to supported provider flags; custom instruction layered on selected compatible adapter, not a security boundary. Mode policy only narrows permissions; cannot grant external write/delete access. Validate against effective agent, project and task-scoped approval at dispatch; don't enable modes blindly.

## Normalized process protocol (proposed)

Request JSON on stdin: schemaVersion, runId, projectId, taskId, workspace path, task prompt, approved plan hash, modeId, modelId, effort, allowed tool/permission set, optional previous session reference. No other task data or secrets. Events JSONL: {v,runId,seq,type,ts,payload}. Types started, log, progress, question, artifact, test_result, tool_request, completed, failed, usage (optional). Enforce size and sequence; unknown/malformed rows logged safely as protocol error; provider stdout/stderr sanitized. Process exit is separate observation; completed event alone not proof tests passed/changes committed. Capture actual exit status, observed git diff, explicit evidence. A fake adapter provides deterministic fixtures for all these events, resume/cancel, malformed output.

Probe on explicit setup/doctor or startup harmless executable/version/capabilities check, never initiate a paid inference solely to detect availability. Save verified capabilities with checked timestamp; refresh on version change. Enforce cost/usage hints as estimated/unknown when provider doesn't report, user approves model/effort.
