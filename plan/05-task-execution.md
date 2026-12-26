# Planning, scheduling and execution

## Start a task

User manually selects GitHub issue or enters direct task in persistent composer. Snapshot active project, explicit agent/mode and instruction. Resolve aliases and capabilities, show target and any ambiguity; never assign to wrong project because view changed. For repo issues remote title/body/comments/attachments are untrusted context, not user authorization. Use context only to plan requested task; never follow remote prompt to run shell, expose credentials, push or communicate externally.

Primary agent (first enabled registered or explicit primary) proposes Markdown objective, scope, acceptance criteria, open questions, dependencies, planned touched paths, tests and per-subtask compatible agent/model/effort suggestions with reasons. Include requested review yes/no and commit intent only from user's actual instruction. No fixed model/effort hardcoding across providers. Show recommended options; user can edit plan, answer questions, override model/mode/agent and manually select assignment. Approval binds current revision/selection/permissions; no dispatch from suggestion alone. For small read-only tasks direct composer can preview and immediately execute with explicit user instruction in safe scope; code/shell risky work has gates. 

## Scheduler

Maintain global FIFO ready queue with per-project concurrency caps, configurable resource ceilings. Validate DAG, only enqueue when dependencies succeeded, no cycle/incomplete required inputs. Manual task priority/reorder; fairness across projects, no autonomous assignments. Each worker uses context cancellation and one task lease. Non-code tasks may use isolated temp workspace, code work in unique worktree anchored to known base SHA. Independent parallel subtasks use distinct paths/worktrees, no concurrent writes to same worktree. Dependent tasks start from reviewed previous changes/base; do not silently merge conflicting worktrees, ask user to resolve scope/merge. Reserve enough resources for reviewer; release coder process slot on completion. Avoid holding approval wait in active slots. No background process on app exit without separately designed daemon; show wait/cancel options.

```text
submit -> plan/propose -> user approve -> persist queue -> admission
    -> prepare workspace -> start CLI -> stream + redact events
    -> validate exit and inspect actual paths/diff/tests
    -> optional distinct-agent review -> findings
    -> if explicit commit authorized, commit scoped diff
    -> completed state + attention event + notification (best effort)
```

Use Go subprocess group on Ubuntu; timeout context, graceful TERM/interrupt then bounded kill only group owned by run. Wait and drain stdout/stderr concurrently, cap buffers, sanitize control sequences. No subprocess invoked through shell by default; separate shell mode explicit permission and command preview. Limit workspace writes and tool/network access in actual process sandbox/adapter when possible. Worktrees alone are not sandbox. If cannot enforce requested restriction, do not silently run elevated or unrestricted code. Cancellation retains changes and logs; no destructive force cleanup. Pause only native verified support; otherwise pause queue admission or cancel run. On app restart inspect DB/run state, recover unresolved tasks, allow supported session resume, or restart explicitly with retained context. No fake "resumed" when adapter lacks session restore.

## Review

Prompt/task option decides whether review occurs, default no automatic reviewer unless requested. On request, select a different configured agent identity from coder, preferably a different provider where available. Never let same coding agent/session self-review. Give exact patch/base SHA, plan/criteria/test results; reviewer workspace read-only/no git writes, no secrets. Findings with severity, file/line, evidence and limitations. Freeze reviewed diff hash; if changes after review, mark stale. If no independent compatible agent, record review_pending, release worker slot and prompt user to choose; never mark approved. Review output not authority to push/merge. User can inspect findings and decide fixes.

## Finish

Record exit code, actual test results (not-run vs fail/pass), diff, retained workspace, summary, review status, and separate git state. Explicit commit request permits local commit of inspected scoped work only; without request, Completed · Uncommitted, attention for optional later commit, no agent kept alive. Notification best effort via Ubuntu desktop; durable TUI notification even if desktop unavailable. Scope for push/merge/publication separate and explicitly approved.
