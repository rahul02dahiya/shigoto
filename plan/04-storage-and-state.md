# Durable local storage and lifecycle

SQLite stored under XDG_DATA_HOME/shigoto/ or ~/.local/share/shigoto. Use private permissions, migrations and DB backup/checks, WAL and single writer, busy timeout. Plans Markdown under private data/project task directories, not automatically inside user repo. Large logs/artifacts stored per run files with DB references and size limits, sanitized. Stable IDs UUID/ULID; dates UTC; all entities project-scoped. Schema proposals below; indexes/foreign keys and transactional event/state update.

| Table | Key columns, constraints |
| --- | --- |
| projects | id PK, name, canonical root unique, repo_remote nullable, base_ref, source_type, config_hash, active, timestamps |
| tasks | id PK, project_id FK, title, source local/github, external_key nullable (unique within project/source), original_user_instruction, remote_status, state, git_state, review_state, timestamps, version |
| plans | id PK, task_id, revision, markdown_path, content_hash, created_by, created_at; unique(task_id,revision); immutable approved revisions |
| questions | id PK, plan_id FK, body, required, answer, answered_at; pending answers remain explicit |
| subtasks | id PK, task_id/plan_id, description, order_idx, recommended_agent/model/effort, selected_agent/model/effort, mode_id, state |
| dependencies | from_subtask,to_subtask, unique edge; DAG validated no cycles |
| approvals | id PK, task_id/subtask/run nullable, action enum execute/commit/push/merge/shell_risk, scope_json, immutable plan/diff/config hash, requestor, status pending/approved/denied/expired, approved_at; one-use nonce where appropriate |
| runs | id PK, task_id/subtask_id, project_id, kind plan/code/review/shell/test, adapter_id/model/effort/mode, config_hash, state, workspace_id, provider_session_ref nullable, started/finished_at, exit_code, retry_parent, last_heartbeat, result_json |
| workspaces | id PK, project_id, task_id/run_id, canonical path unique, branch/ref, base_sha, original repo head, lease state, retained_until, status |
| events | seq INTEGER PK, project_id, task_id/run_id, type, payload_json sanitized, timestamp; cursor index(project_id,seq), (run_id,seq) |
| review_findings | id PK, review_run_id, reviewed_run_id, diff_hash, severity, file/line, finding, evidence, status |
| artifacts | id PK, run_id, kind log/diff/test/plan/report, relative private path, hash, byte_size, timestamps |
| attention | id PK, task_id, kind question/approval/failure/review/commit, text, created_at, resolved_at; independent of running slot |

Use separate git_state (none/uncommitted/committed/push_requested/pushed), review_state (not_requested/pending/accepted/changes_requested/failed); do not overload task state. A completed task can have unresolved commit attention, not an active worker.

```text
Task: draft -> planning -> needs_answers -> ready_for_approval
     -> queued -> running -> [review_pending -> reviewing -> changes_requested]
     -> completed / failed / cancelled / interrupted
Run: queued -> starting -> running -> succeeded / failed / cancelled / interrupted
Git: none -> uncommitted -> committed -> pushed (only separate authorized action)
```

- Required question unanswered blocks dispatch; user edits/revises plan invalidates old execution approval. Approval binds task/plan hash, selected agents/models/modes, workspaces and permitted effects. Changing scope needs fresh authorization.
- Review requested during instruction stays pending until independent reviewer completes; if no reviewer, release coder slot, task attention. If reviewer reports issues, display findings; additional implementation only with approved plan scope/explicit retry. No fabricated acceptance.
- Persist transitions + events in same transaction; event sequence monotonically increases. Acquire task version/lease before starting process. New run IDs per retry, recover recorded interrupted jobs without duplicate execution. On crash don't infer success from process exit unknown; inspect retained workspace and provider session reference, mark interrupted if no proven result. Never kill PID found in stale DB unless identity/live ownership verified.
- Cache GitHub remote issue data separately from local status; retain last successful refresh/staleness/errors. Unique remote identity uses repo + issue number, one task link per imported issue. Local tasks never need remote issue.
