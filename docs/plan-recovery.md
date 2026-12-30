# Private plan notes and local run recovery

These commands are for the local Linux CLI. They do not contact providers,
commit, push, delete worktrees, or automatically retry anything.

## Editable plan revisions

1. Create a draft and prepare a fixture or process plan as usual.
2. Run `shigoto plan-export TASK_ID`. It creates a new file under the app's
   data directory (`~/.local/share/shigoto/plans/` by default). File names
   include both task ID and current plan revision hash. The directory must
   be owned by you and private (0700); exported files are 0600.
3. Open the printed Markdown path in your editor. Edit only the notes
   section at the end. The immutable preview (project, selected agent,
   mode, executable, scope and base where applicable) and revision header
   are checked on import. Do not paste credentials, tokens or API keys into
   notes; approved notes are persisted locally and sent to the selected
   provider for real process tasks.
4. Run `shigoto plan-import TASK_ID`. It refuses stale or altered immutable
   previews, symlinked/hard-linked/non-private files, and oversized notes.
   A successful import prints the revision and a new exact approval hash.
5. Inspect the new revision, then explicitly `approve TASK_ID NEW_HASH`
   before running with that hash. Any earlier hash is invalid for the
   changed content. Execution still uses the same configured permission
   scope, exact project/base, and registered provider/executable; notes
   cannot alter those settings. Fixture plans never launch a real provider.
6. To edit again before approval, export the new revision and edit that
   file. Existing exports are never silently overwritten. Already approved,
   running or terminal plans cannot be modified through these commands.

For isolated experiments, pass the same `-data` and `-config` options to
every command; use a private disposable directory rather than a real work
repository. Exports remain on disk until you remove them.

## Explicit interrupted-run recovery

A new run lease records the owning Linux boot ID, PID namespace, process
PID and process start identity. Normally the runner finalizes the lease.
If its process exits unexpectedly, inspect `shigoto show-run TASK_ID`.
To attempt release, use the exact run ID printed there:

```sh
shigoto recover TASK_ID RUN_ID
```

Recovery refuses when the owning process is still live or its identity
cannot be verified. PID reuse is distinguished by the process start
identity. If a retained workspace was already allocated and the current
boot is the same as the recorded boot, recovery refuses even if the
original Shigoto process is gone: native CLI descendants might still be
running. On this same machine, after a genuine system reboot, retry the
command to prove the old process tree ended. An owner proven dead before
workspace allocation can be recovered on the same boot because no agent
could yet have launched.

A successful recovery marks the task and its exact lease interrupted,
releases its concurrency slot, keeps any recorded worktree and marks
its Git state unknown. It does not send a kill signal using a restored
PID, replay the task, or dispose of potentially valuable edits. Inspect
the retained tree before deciding whether to create a new task.

Limitations: use the database on the same machine, not a copied or
network-shared database across hosts. Older interrupted runs created before
ownership metadata existed have no proof and are deliberately refused;
they require separate operator inspection. For a separate interrupted review, inspect
`shigoto show-review TASK_ID`, then after a confirmed reboot use
`shigoto recover-review TASK_ID REVIEW_ID` with the displayed exact review ID.
This leaves the task completed/uncommitted with review pending, records the
old review as interrupted with no verdict, releases the review slot, and
requires a new review plan and approval. Local commit approval remains
unavailable while independent review is pending.
