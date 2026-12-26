# Stakeholder decision record — 26 December 2026

| Question | Answer |
| --- | --- |
| Core architecture? | Local-first Go, Bubble Tea/Lip Gloss/Bubbles, SQLite and Git; existing wireframes foundation, Ubuntu-first. |
| Specific AI vendor? | Provider neutral, any compatible configured agent. One file per agent, main config references file paths; new compatible AI by config (adapter if protocol differs). |
| First agent? | First configured/enabled AI supplies suggestions for decomposition, assignment, model and effort (low/medium/high where supported). It recommends; user chooses/approves. |
| Task source? | GitHub assigned work plus local direct task in persistent bottom command bar. No need to create GitHub issue. |
| Command syntax? | `@agent:<id>`, `@mode:<id>` autocomplete, then freeform instruction. |
| Modes? | Planning, coding, shell, custom. Agent-native available modes shown per selected AI, custom modes configured and attached separately. Compatible modes only. |
| Multiple projects? | Yes concurrently. Separate project contexts/workspaces/tasks/history; project switcher, shared monitor/global & per-project limits. |
| Auto-assignment? | No, manually choose task/agent after primary AI recommendations. Model/effort user can override. |
| Review? | Task prompt decides whether automatic review required. Reviewer must be a separate agent from coder, preferably different provider; no self-review. |
| Commit? | Explicit prompt directive authorizes scoped local commit; otherwise task ends with Completed · Uncommitted, summary and optional later approval. No active process waiting. |
| Desktop notification? | Ubuntu desktop best effort; if unavailable, show durable TUI message. |
| Push or merge? | Separate explicit authorization; not implicit in task, mode, plan or commit. |
| Planning output? | Low-level Markdown documents in repo; no code build yet. |

## Open implementation details (not blockers for this plan)

- Go/library version, SQLite driver and exact safe CLI adapter flags/version mapping; use actual installed providers and docs before implementing. Choose TOML schema and default project selection with user review if names matter. Native mode detection source per provider; no guessing.
- Exact config names/paths and command palette hotkeys, editor behavior, optional shell allowed-command policy and sandbox mechanism. Proposed examples are illustrative.
- Process exit/restart strategy, max concurrent and log retention defaults; need reliable cancellation and no daemon assumption for MVP. 
- Multi-worktree integration strategy for dependent subtasks; human resolves overlapping changes and explicitly approves merge; no auto-merge.
- Pricing/usage display only when provider reports or documented estimate, never guarantee free usage; real CLI credentials not needed for fake test phase.
- GitHub auth preferred method (existing trusted gh CLI or user-provided appropriate token), read scopes, later write integration separate permission.
- Independent reviewer availability and selected provider preference, review severity gate and who decides to fix findings. No fake approval.
- No new code or provider setup until user asks. Earlier README and diagrams stay untouched; latest confirmed planning decisions here override contradictory earlier proposals.
