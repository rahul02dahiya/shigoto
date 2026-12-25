# Shigoto — TUI wireframes

> Design draft • v0.1 • All screens below are proposals, not implemented features. Examples use fictional project data.

Shigoto is keyboard-first. One consistent shell holds the views; only the main pane changes. Rendering should work in an ordinary terminal without a browser or mouse.

## 0. Navigation and visual system

```text
+-- SHIGOTO / demo-project -------------------  2 running | Online --+
| Home | Issues | Plans | Agents | History | Settings               |
+-------------------------------------------------------------------+
|                                                                   |
|                   Active view                                    |
|                                                                   |
+-------------------------------------------------------------------+
| [Tab] focus  [/] search  [:] command  [?] help  [Esc] back          |
+-------------------------------------------------------------------+
```

- Use a restrained dark theme; inherit terminal background when possible. A single accent color identifies focus.
- Status is communicated by text and symbol, not color alone: [>] running, [?] needs input, [!] blocked, [x] failed, [✓] verified, [-] idle. Use plain ASCII equivalents in limited terminals.
- Keep task IDs, agent names, and most important next actions visible. Avoid fabricated percentages: show completed subtasks, observed test results, or elapsed time instead.
- Wide terminals (120+ columns): three panes. Medium (80–119): issue list + detail; agent detail opens on demand. Narrow: one pane + tabs, with no horizontal scroll required.
- Global keys: `Tab / Shift+Tab` focus, arrows or `j/k` select, `Enter` open, `Esc` back, `/` search, `:` command palette, `?` help. Do not intercept normal typing inside text fields.
- Show destructive or external writes in an explicit, scoped confirmation modal. Default focus is Cancel. Never display secrets, raw environment variables, or access tokens in logs.

## 1. Home — start work / daily briefing

```text
+-- SHIGOTO / Home -------------------- Fetched 09:00 | 2 running --+
| Today: 7 assigned | 2 open | 2 active | 1 review | 1 test | 1 done |
+----------------------+--------------------------------------------+
| Priority queue       | Suggested next actions                     |
| > EX-104 [OPEN]      | 1. Plan EX-104: no approved plan yet       |
|   EX-105 [ACTIVE]    | 2. Review EX-105: tests awaiting result    |
|   EX-106 [REVIEW]    | 3. Inspect EX-106: new commit detected      |
|   EX-107 [TEST]      |                                            |
|   EX-108 [BLOCKED]   | Changes since last successful refresh      |
|                      | + 1 assigned issue; + 1 new commit         |
+----------------------+--------------------------------------------+
| [r] refresh  [Enter] details  [p] plan  [a] agents   [:] command  |
+-------------------------------------------------------------------+
```

- Show remote tracker status separately from local agent status; refreshing does not modify tickets.
- Include only verified new activity; show the last successful refresh and errors separately.

## 2. Issues — browse and filter

```text
+-- Issues ----------------------------------------  GitHub / Demo --+
| Search: [____________]  Assigned: me  Status: All  Sort: priority |
+--------------------------+----------------------------------------+
| ID      Remote   Local   | Selected: EX-104                        |
| > EX-104 Open     Idle   | Improve account summary layout         |
|   EX-105 Active   Code   | Priority: High | Updated: Today         |
|   EX-106 Review   Idle   | Existing plan: none                     |
|   EX-107 Testing  Test   | Branch / PR: not linked                 |
|   EX-108 Open     Blocked| [Open details] [Generate plan]          |
+--------------------------+----------------------------------------+
| [/] filter  [r] refresh  [Enter] open  [p] plan  [Esc] Home       |
+-------------------------------------------------------------------+
```

- Empty: distinguish no assigned issues from an unavailable tracker and a filtered-out result.
- Errors: retain cached rows with a stale indicator. Retry explicitly or on the configured refresh interval.

## 3. Issue detail — inspect before planning

```text
+-- Issue EX-104 | Open | High -----------------------------------+
| Overview | Activity | Plan | Runs                                 |
+------------------------------------------+----------------------+
| Improve account summary layout          | Local context        |
| Description: tidy spacing and labels    | Branch: none         |
| Acceptance criteria:                     | Last commit: --      |
| [ ] keyboard navigation                  | Plan: not created    |
| [ ] layout remains readable              | Agents: idle         |
|                                          |                      |
| Recent tracker / repository activity     | [Generate plan]      |
| 09:05 issue assigned                     | [Open source link]   |
+------------------------------------------+----------------------+
| [p] plan  [a] activity  [o] source  [Esc] Issues                  |
+-----------------------------------------------------------------+
```

- Show source and timestamps for linked commits and pull requests. Distinguish unknown from none.
- If a plan exists, offer Open/Revise; do not regenerate or overwrite the user's answers silently.

## 4. Plan editor — review and answer questions

```text
+-- Plan EX-104 / revision 2 ---------------- Awaiting answers --+
| File: plans/EX-104.md | Saved 09:10 | Changes detected            |
+--------------------------------------+---------------------------+
| Steps                                | Open questions            |
| 1. Inspect current component         | Q1: keep existing keys?   |
| 2. Update layout                     | Answer: [____________]    |
| 3. Add keyboard tests                | Q2: target narrow width?  |
| 4. Run checks                        | Answer: [____________]    |
|                                      |                           |
| Risk: shared component               | 0 of 2 answered           |
+--------------------------------------+---------------------------+
| [e] open in editor  [r] reload  [s] save  [c] continue  [Esc]     |
+------------------------------------------------------------------+
```

- Save plans and question answers as durable Markdown files; support external editor and reload.
- On continue, validate answers and show the changed plan before approval.
- If a required answer is missing, the issue remains Waiting for answers. Do not dispatch agents.

## 5. Execution review — approval gate

```text
+-- Ready to execute EX-104 ---------------------------------------+
| Plan v2 reviewed | Questions: 2/2 answered                       |
|                                                                  |
| Agent / task             Workspace          Permission scope     |
| Planner (complete)       read-only          inspect only         |
| UI agent                 shigoto/EX-104-ui  edit/test locally    |
| Test agent (after UI)    same task context  test locally         |
|                                                                  |
| Network: approved providers only    Push/merge: NOT approved     |
| Max concurrency: 2                 Budget: user-configured     |
|                                                                  |
|               [Cancel]        [Approve & run locally]            |
+------------------------------------------------------------------+
```

- Confirm exact task scope, plan revision, workspace and permissions. Approval is for that run only.
- Git push, PR publication, merge, tracker status updates and other external actions remain separate explicit approvals.
- Detect overlapping file edits before parallel dispatch; use dependency order or isolated worktrees.

## 6. Agent monitor — live parallel execution

```text
+-- Agents ---------------------------------------- 2/3 running --+
| Agent             Work item   Stage    Observed progress        |
| > ui-agent        EX-104      Coding   1/3 subtasks verified      |
|   backend-agent   EX-105      Testing  8/10 tests passed         |
|   reviewer        EX-106      Waiting  needs approval            |
+----------------------+-------------------------------------------+
| Selected agent       | Live activity (sanitized)                 |
| Workspace: EX-104-ui | 09:14 Started approved task              |
| Model: configured    | 09:15 inspected component                |
| Elapsed: 03:24       | 09:16 patch proposed                     |
| State: Running       |                                           |
+----------------------+-------------------------------------------+
| [Enter] detail [l] logs [s] request stop [r] retry failed [Esc]   |
+------------------------------------------------------------------+
```

- Parallel jobs are processes or executor sessions, not necessarily threads.
- Record events, actual subtask completion and exit status. Show unknown progress as Unknown, not 0%.
- Stop request should be graceful first with an explicit follow-up for forced termination; preserve logs and workspaces.

## 7. Agent detail — logs, changes, test evidence

```text
+-- Agent ui-agent / EX-104 ---------------------------------------+
| Status: Running | Plan: v2 | Workspace: EX-104-ui                 |
| Activity | Logs | Changes | Tests                                |
+------------------------------------------------------------------+
| 09:14 Task accepted                                              |
| 09:15 Read src/example.go                                        |
| 09:16 Edited 1 file                                              |
| 09:17 Running checks ...                                         |
|                                                                  |
| Tests: pending      Changes: 1 file       Branch: local only      |
+------------------------------------------------------------------+
| [f] follow [/] search logs [d] inspect diff [s] stop [Esc]       |
+------------------------------------------------------------------+
```

- Log output is sanitized, scrollable and bounded. Follow mode can be paused.
- Show test command, exit result, and where evidence is stored. A successful agent exit alone does not mean tests passed.

## 8. Blocked items — questions and failures inbox

```text
+-- Attention ----------------------------------- 3 items --------+
| > [?] EX-104  Clarification required             09:10          |
|   [!] EX-105  Test failed: assertion mismatch   09:12          |
|   [?] EX-106  Publish PR approval requested     09:13          |
+----------------------------------------------------------------+
| Selected: EX-104                                                 |
| Required input: answer Q2 in plans/EX-104.md                     |
| No further execution until the plan is reviewed.                |
| [Open plan] [Defer]                                              |
+----------------------------------------------------------------+
| [Enter] resolve  [d] defer  [r] retry where safe  [Esc]          |
+----------------------------------------------------------------+
```

- Make the blocker and smallest required user action explicit. Retrying never bypasses a stopped, denied or unresolved approval.

## 9. Review — inspect and decide what leaves the machine

```text
+-- Review EX-104 -------------------------------- Local branch --+
| Result: tests passed | 3 files changed                          |
|                                                                  |
| [x] Approved requirements implemented                           |
| [x] Test command completed                                       |
| [ ] Human review complete                                        |
|                                                                  |
| Change summary: layout + keyboard navigation                    |
| External tracker: no changes submitted                           |
|                                                                  |
| [View diff] [Request rework] [Approve specific publish action]   |
+------------------------------------------------------------------+
| [Esc] back     [Enter] selected action                            |
+------------------------------------------------------------------+
```

- Verify the actual diff, relevant tests and selected branch before any approved publication. No automatic merge.
- Rework creates a new plan revision or explicit task, not a hidden change to prior approval.

## 10. History and resume

```text
+-- History ------------------------------------------------------+
| Search: [__________]  Status: All                                |
| Date/time        Work item   Result     Plan    Evidence         |
| > Today 09:18    EX-104      Review     v2      3 tests passed    |
|   Today 09:12    EX-105      Failed     v1      test log          |
|   Yesterday      EX-102      Complete   v3      verified          |
+------------------------------------------------------------------+
| Selected: EX-104  | workspace retained | last event 09:18        |
| [Open run] [Resume if allowed] [Archive]                         |
+------------------------------------------------------------------+
```

- Persist events, plan versions, run identifiers and state. After restart, reconcile running sessions before retrying. Never assume an interrupted job completed.

## 11. Integrations and model providers

```text
+-- Settings / Integrations --------------------------------------+
| Work sources        | Connected as        | Scope          State  |
| > GitHub            | personal account    | selected repos Ready  |
|   Other tracker     | --                  | --             New    |
|                                                                  |
| Model providers     | Credential          | Test status          |
|   Provider A        | configured          | not tested           |
|   Provider B        | --                  | not connected        |
|                                                                  |
| [Add] [Test connection] [Edit] [Disconnect]                      |
+------------------------------------------------------------------+
```

- MVP starts with a read-only GitHub adapter. Provider names and available models come from configuration, not hard-coded assumptions.
- Store secrets securely outside repository files, hide credential values in UI and logs, and test only the approved connection.
- API usage can be limited or billable; show actual provider responses instead of promising free inference.

## 12. Configuration and permissions

```text
+-- Settings / Preferences ---------------------------------------+
| Workspace root          [~/work/shigoto-demo]                     |
| Max parallel tasks      [ 2 ]                                     |
| Tracker refresh         [ 5 min ]                                 |
| Default plan folder     [ plans/ ]                                |
| Theme                   [ Terminal default v ]                   |
| External writes         [ Ask every time ]                        |
| Read-only mode          [ On ]                                    |
| Log redaction           [ On ]                                    |
|                                                                  |
| [Save] [Cancel]                                                   |
+------------------------------------------------------------------+
```

- Defaults favor read-only and least privilege; adding an integration does not authorize external writes.
- Configuration changes affecting a running session apply to new runs unless the user explicitly restarts a current one.

## 13. Command palette and help

```text
+-- Command palette ----------------------------------------------+
| : [plan EX-104____________________________]                    |
| > work start           Refresh and show assigned work          |
|   work plan EX-104     Create or open a plan                    |
|   work continue EX-104 Review answers and request approval      |
|   work agents          Show active agents                       |
|   work history         Browse previous runs                     |
|   work settings        Open settings                            |
+----------------------------------------------------------------+
| [Enter] execute selected command   [Esc] dismiss               |
+----------------------------------------------------------------+
```

- Suggested commands are a draft; maintain one action model so command palette and key bindings share validation and permissions.
- Help lists only available commands and current focus shortcuts.

## 14. First launch and connection errors

```text
+-- Welcome to Shigoto --------------------------------------------+
| No integrations configured                                       |
|                                                                  |
| [Connect GitHub]   [Explore demo without credentials]             |
|                                                                  |
| If offline: Open local history / Retry connection                 |
| Last refresh: never                                               |
| No work will be modified until you explicitly approve it.        |
+------------------------------------------------------------------+
```

- Demo uses fictional issues and does not call real providers.
- For expired credentials or rate limits, preserve local data and display a concise retry/reconnect action.

## Screen flow

```text
First launch -> Home -> Issues -> Issue detail -> Plan review
                                      |               |
                                      |         Questions pending
                                      |               |
                                      +------> Execution review
                                                      |
                                               Approved locally
                                                      |
                   History <---- Review <---- Agent monitor
                     |               |                |
                     +---- Resume ---+---- Attention -+
Settings and Command palette are reachable from every view.
```

## Implementation priorities

1. Shell, demo data, Home, Issues and issue detail.
2. Read-only tracker adapter, plan persistence, plan review and approval gate.
3. Agent events, monitor, attention inbox, stop/cancel and recovery.
4. Review, history, alternate providers and settings.

The initial release does not need a mobile app, website, background server, or local model. Keep those as optional extensions.
