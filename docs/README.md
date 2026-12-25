# Shigoto design documentation

This directory holds the design for the planned keyboard-first terminal UI. The project is pre-alpha; no screen here is a claim of existing functionality.

## Start here

[Complete TUI wireframes](tui-wireframes.md) — all screens, states, keyboard shortcuts and transitions.

| Area | Screen |
| --- | --- |
| Shell | [Navigation and visual system](tui-wireframes.md#0-navigation-and-visual-system) |
| Daily work | [Home](tui-wireframes.md#1-home--start-work--daily-briefing) · [Issues](tui-wireframes.md#2-issues--browse-and-filter) · [Issue detail](tui-wireframes.md#3-issue-detail--inspect-before-planning) |
| Planning | [Plan editor](tui-wireframes.md#4-plan-editor--review-and-answer-questions) · [Execution approval](tui-wireframes.md#5-execution-review--approval-gate) |
| Execution | [Agent monitor](tui-wireframes.md#6-agent-monitor--live-parallel-execution) · [Agent detail](tui-wireframes.md#7-agent-detail--logs-changes-test-evidence) · [Attention](tui-wireframes.md#8-blocked-items--questions-and-failures-inbox) |
| Review and continuity | [Review](tui-wireframes.md#9-review--inspect-and-decide-what-leaves-the-machine) · [History and resume](tui-wireframes.md#10-history-and-resume) |
| Setup | [Integrations](tui-wireframes.md#11-integrations-and-model-providers) · [Preferences](tui-wireframes.md#12-configuration-and-permissions) · [Commands](tui-wireframes.md#13-command-palette-and-help) · [First launch](tui-wireframes.md#14-first-launch-and-connection-errors) |

## First implementation test

Build a small local Go/Bubble Tea demo that can switch between Home, Issues and Detail using keyboard input and fictional records. No real integrations or agent execution needed until navigation, focus, resizing and empty states work.

See the [project README](../README.md) for the overall architecture and roadmap.
