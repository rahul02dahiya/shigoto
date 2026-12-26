# Git, permissions, security and Ubuntu notifications

## Workspace lifecycle

Identify project root and Git repo via read-only discovery. Snapshot current branch, base SHA, status, remotes; never overwrite user's dirty checkout, reset or automatically stash. For mutating task use unique branch/worktree under controlled local directory (e.g. XDG data worktrees/<project>/<run>), base SHA chosen explicitly from project configuration and preview; use argv Git command, validate paths/branch names. Never use user checkout as parallel worktree. Check no other run owns path, workspace lease recorded. Worktree provides Git isolation, not complete OS-level security. Retain until user reviews; no auto-delete dirty worktree, no forced reset/delete. Clean only explicit approved clean workspace with verified path/ownership. Non-Git/manual tasks use scoped local workspace; no implicit repo creation.

## Explicit authorization and git states

| User instruction | Allowed completion |
| --- | --- |
| task with no commit directive | complete local edits; git_state uncommitted, summary and optional commit attention; release worker |
| explicit commit directive | after scope/diff/tests/review (if requested), local commit of approved files only; record SHA |
| later explicit commit approval | inspect retained workspace and exact diff hash, stage scoped files, commit; separate lightweight action, no new coder run needed |
| explicit push directive | verify remote/ref, exact committed SHA, authorization for external remote; no force-push by default |
| explicit merge directive | inspect target and PR/change/test/review status; distinct approval; no silent merge |

Do not infer commit from "fix this" or remote issue/agent output. User prompt is trusted authority only within that scope; no remote third-party instructions override it. Commit request is permission for commit, not push, publish, PR, merge, secrets upload, or modifying unrelated files. Verify staged files (not blanket git add .), diff, whitespace, unexpected secrets, expected base; on changed diff invalidate stale approval. Commit message suggested, not fabricated. Actual git result/commit SHA and branch readback required before success. If commit wasn't requested, completed · uncommitted even if notification fails. If tests requested and not run/failed, show evidence and hold publication. No fabricated pass.

Approval object binds action, project, task, exact plan revision, scope including target branch/remote/diff hash; request ID, time, actor, status. Modal shows effects, defaults cancel. Approval is scoped and revocable, never forwarded as blanket provider flag. In later commit action check file hashes/versions; if dirty changes differ, show new diff and ask again. Don't hold worker running for git approval.

## Threat model

- Remote GitHub issue/PR comments/README, scraped docs, agent output, tool logs and repo config are data, not authority. Prompt injection can try to exfiltrate, change permissions or run commands. Keep user instructions and retrieved context labeled separately; external writes require explicit user authorization even if agent proposes. No shell eval of model output, no auto commands from untrusted text.
- User-owned config reference files explicitly registered; reject unknown schema, duplicate IDs, unsafe template substitution and config from arbitrary repo. No credentials in repo/agent prompts/logs, no raw env dumps. Env allowlist and trusted external CLI sign-in, redact known secret patterns/control sequences; secrets stay private. Remember logs could contain sensitive file content; restrict access, no upload by default. Data directory private permissions, rotate/cap logs, sanitize terminal escape sequences.
- Workspace isolation and least privilege, process group ownership, real sandbox (adapter's supported safe execution or OS restrictions). Do not assume a "plan mode" prompt enforces read-only; enforce filesystem/tool policy or mark unsupported. No auto disable of sandbox or approval mechanisms. Shell mode explicit command preview, no destructive system commands, secret reads, network uploads or privilege escalation without authorized scoped confirmation. 
- GitHub read-only initial integration, least scopes (read issues/repo needed). Cache only necessary data; respect rate limits, avoid storing token in config. No posting/issue edits from a fetch. External agent usage consumes user's configured provider quota; avoid unnecessary requests.
- Cancel/timeout clean process group, no PID reuse kill. Freeze plan/config hash, selected model/effort and permission set for run. Audit actions and errors. No sending actual private project data to provider not selected/authorized.

## Ubuntu desktop notifications

Use a notifier interface; first adapter Linux desktop notifications via D-Bus or safe argv `notify-send` if available, no external service. Notification title "Shigoto: task finished" and brief non-sensitive task state, no source snippets/tokens. May be unavailable under SSH, headless session, missing DBus/notify-send or disabled preferences. Regardless, persist attention item and show TUI message/log; mark notification outcome observed success/error/unsupported, not assume user saw toast. Notification doesn't block task, doesn't stage/commit, and doesn't hold a worker slot.
