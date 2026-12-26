# TUI and persistent command bar

Use existing [wireframes](../docs/tui-wireframes.md) as baseline; this file corrects hidden-only command palette to persistent input and adds multi-project context/native/custom modes.

```text
+-- SHIGOTO / [Project: RewaRoutes v] -------- 3 running | 1 attention --+
| Home | Issues | Plans | Agents | History | Settings                   |
| ... active view (responsive panes) ...                                |
|                                                                       |
| Current: rewa / agent: codex / mode: plan / model: auto-suggestion     |
| > @agent:codex @mode:plan Inspect authentication flow                 |
+-- [Enter] submit  [Tab] autocomplete  [Esc] defocus  [?] help --------+
```

Always reserve bottom composer area, visible even in narrow layouts; history/detail/agent monitors don't hide composer. Focus shortcuts must not intercept typing, autocomplete popup keyboard navigable, project switcher explicitly displays destination. Wider terminals multi-pane, medium two panes, narrow one active pane. Use terminal theme/accent, text/ASCII status fallback, resize tests. Modal approval default Cancel, show exact command/project/branch/effect. No secret rendering. Use Bubble Tea Model/Update/View, typed messages, context-aware async commands; bounded log streams/viewport, throttle render updates. No synchronous network or subprocess in Update; single application service receives intents. TUI reconstructs state on restart from store rather than relying on ephemeral view.

## Main sections

- Home global/per project summary, assigned work, completed/queued/attention counts, verified status, refresh errors/stale data.
- Issues: GitHub assigned/local tasks filters, remote status separate, local plan/run linkage; details source links and activity. No automatic tracker writes.
- Plans: Markdown draft via external editor/reload/save, questions/answers, recommendation matrix, review required or not, execution approval screen.
- Agents: all projects' active jobs with run IDs, current operation, log view, artifacts/tests, block/cancel; pause only supported. Completed uncommitted work moves to History/attention, not running.
- History: completed/failed/cancelled/interrupted, retry/resume available, inspect diff/review/test, optional later Git action.
- Settings: active project registry, primary and agent configs status, modes list, model capabilities, concurrency, integrations, notifications, config validation/doctor.
- Attention accessible from Home and command bar: pending questions, failures, unavailable reviewer, commit confirmation; clear message for next action.

## Composer grammar (draft)

```text
@agent:codex @mode:plan Inspect the repository authentication flow
@agent:claude @mode:code Fix the approved issue and run tests; review with another agent
@mode:shell git status
```

Mentions are structured leading tokens, parsed as tokens not arbitrary replacement. Accept `@agent:<stable-id>`, `@mode:<stable-id>` in any leading order; duplicate/conflict/unknown mention fails with suggestions. `@agent:` lists enabled compatible agents, `@mode:` lists selected agent native and compatible custom modes with source; display unavailable reasons. Freeform body preserved literally, support quoted text/escaped leading at-sign. Do not execute text containing incidental @ strings in body. If agent omitted, primary agent recommendation (never automatic assignment). If mode omitted, current mode shown explicitly and user confirms scope. Optional model and effort selection control after recommendation; task review setting yes/no at instruction time, override with confirmation. Local direct task saved in history without GitHub issue. Commands such as /help, /projects, /switch, /config-check, /cancel, /resume, /commit are local intents, not arbitrary shell commands. Shell mode uses argv parsing/explicit preview, never untrusted plan text eval. Autocomplete provider files/modes not secrets; focus and cancel preserve drafts. Show composer project and target at submit, never silently switch due to asynchronous updates.
