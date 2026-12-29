# Shigoto

**A local-first, extensible terminal work orchestrator for AI agents.**

Shigoto (仕事, Japanese for *work*) is an early-stage open-source project for organizing work, coordinating AI agents, and keeping their progress visible from a single interactive terminal interface.

> **Project status:** MVP foundation / pre-alpha. The current code provides a local draft dashboard, strict TOML configuration and durable SQLite draft storage. Fixture-only planning and approval and read-only GitHub CLI issue listing are incrementally implemented; an explicitly approved offline JSONL wrapper CLI requires Ubuntu bubblewrap. A distinct read-only offline reviewer and explicit local commit approval are available; opt-in native Codex, Claude, Antigravity (`agy`) and legacy Gemini CLI adapters are available; direct model API clients, persistent background scheduling, and push/merge are not implemented. See [development status](docs/development.md).

## Vision

Start a work session, discover what needs attention, choose a task, review its plan and let agents work in parallel. Keep humans in control of decisions, credentials, and changes to external systems.

Shigoto is intended to be useful beyond software development. GitHub is the first integration, not a dependency of the core design.

## Planned workflow

1. **Discover** — fetch assigned work from connected integrations and show statuses, recent activity and next actions.
2. **Plan** — inspect issue context, existing plans and relevant repository history. Save a Markdown plan with open questions.
3. **Review** — let the user edit the plan and answer questions before approving execution.
4. **Execute** — run approved tasks concurrently using isolated Git worktrees when modifying code.
5. **Track** — stream agent activity and show real progress, blockers, test results and review status in a live TUI.
6. **Resume** — persist task state so interrupted work can be picked up safely.

## Proposed architecture

| Layer | Purpose |
| --- | --- |
| Terminal UI | Interactive dashboard, keyboard navigation, commands and live status |
| Orchestrator | Task lifecycle, plan approvals, scheduling, concurrency and cancellation |
| Integration adapters | GitHub first; additional issue trackers and tools later |
| Model and executor adapters | Connect supported model APIs and external agent CLIs; optional local inference later |
| Local storage | SQLite for durable task state, events and references to plans |
| Workspace manager | Isolated working directories or Git worktrees for code tasks |

**Proposed stack:** Go, Bubble Tea, Lip Gloss, Bubbles, SQLite and Git.

## MVP roadmap

- [ ] Initialize the Go project and basic terminal dashboard.
- [ ] Add a read-only GitHub integration for assigned issues and recent activity.
- [ ] Display issue details, statuses, and available plans.
- [ ] Generate and persist plans and clarification questions.
- [ ] Support explicit user approval and resumable task state.
- [ ] Run multiple independent agent jobs with live logs and cancellation.
- [ ] Add model and tool adapters, sandboxing, tests, and recovery.

Reminders, research tools, additional integrations, and a mobile/remote interface are potential future extensions.

## Design principles

- **Local-first:** Run the coordinator locally, with durable on-device state.
- **Provider-neutral:** Keep model APIs and agent CLIs behind replaceable adapters.
- **Human-in-the-loop:** Do not push, merge, or publish changes without explicit authorization.
- **Least privilege:** Keep API tokens out of source control, minimize permissions, and isolate workspaces.
- **Honest progress:** Report observed task states and test results, not invented completion percentages.
- **Extensible:** New work sources and tools should not require rewriting the core orchestrator.

## Inspiration

Existing projects worth studying include [Agent Deck](https://github.com/asheshgoplani/agent-deck), [OpenAI Symphony](https://github.com/openai/symphony), and [Crush](https://github.com/charmbracelet/crush). Shigoto is planned as an independent implementation, not a fork of these projects.

## License

[MIT](LICENSE).
