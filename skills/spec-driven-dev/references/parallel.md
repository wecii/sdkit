# Parallel work

Default is sequential. Parallel runs multiply token use, so use them only when they save wall-clock time on genuinely independent work.

## When
Use parallel only if all hold: risk is `medium` or `high`, at least two tasks have disjoint write sets, and the host can run subagents
(or you can run separate CLI processes, see `hosts.md`). Otherwise run tasks in order.

## Task format (in `tasks.md` and plan.md section 5)
```
- [ ] T3 Add retry to the importer | role: developer | size: medium | writes: services/importer/ | after: T1
```
- `role:` one of `developer`, `test-writer`, `devsecops`, `engineer`.
- `size:` `small|medium|large`: picks the model tier for the task (`model-routing.md`). Optional with `ROUTING=off`; with `ROUTING=on` (tiered) `sdkit sdd advance proposed` refuses a task that names a `role:` and has no `size:`. `sdkit plan waves` shows it and otherwise ignores it.
- `writes:` comma-separated paths or directories the task may change. Anything not listed is read-only for that task.
- `after:` task ids that must be done first (omit if none).

`sdkit plan waves tasks.md` groups tasks into waves: tasks in one wave have no dependency on each other and no overlapping
`writes:`. Tasks with overlapping writes land in different waves. Run it, show the user the waves in the plan, and follow them. A wave never has more than `MAX_PARALLEL` tasks: a larger group is split and the rest waits for the next wave.

## Safe parallel pairs
| Pair | Why it is safe |
|---|---|
| `test-writer` ‖ `developer` on one DoD item | Only when the test and the interface are fixed in the plan first; the developer must not edit the tests |
| `developer` ‖ `developer` | Disjoint `writes:` only |
| `developer` ‖ `devsecops` | Source vs pipeline/infra files |
| `verifier` ‖ `reviewer` ‖ `security-auditor` | All read-only on the same final diff, none sees the others' output (`high`; `MAX_PARALLEL` must allow it, else the verifier and one reviewer first) |
| `analyst` ‖ `scout` | Intake: the scout answers questions that come from the raw task text, not from the analyst's brief |
| `engineer` ‖ `scout` | `medium`/`high` explore: the engineer drafts from the analyst's brief, the scout answers code questions; neither waits for the other |

Never parallelize: the `verifier` with the implementer or any writer, two writers on one file, anything that depends on a result that is not finished.

## Where it runs
Everything runs in the main checkout; no worktree is created or required. Tasks in one wave do not overlap in `writes:`, so they can work side by side in the same directory; if you do not want that, run them one at a time (`PARALLEL=off`). After each wave the orchestrator runs `sdkit plan writes` (a task that touched a path outside its `writes:` is a plan error: stop, tell the user, fix the plan), then `<verify> --fast`, and only then starts the next wave. `sdkit worktree` still exists for people who want a separate checkout, but the workflow never asks for it. A host that cannot run subagents runs the role as a separate process: `sdkit run-role <role> --handoff <file>`.

## Limits
`MAX_PARALLEL` in `<project-dir>/sdkit.env` (default 3) is the most subagents or `sdkit run-role` processes running at once. `sdkit plan waves` enforces it when it builds waves; never start more than that, also not for read-only reviewers, unless the user raises it. Each gets a handoff brief (`handoff.md`), not the conversation.

## Dispatch rules (opt-in, `sdkit dispatch`)
`PARALLEL` (default `on`; `off` in `sdkit.local.env` makes everything below refuse and tasks run in order). `sdkit dispatch claim <id> tasks.md` refuses a task that is already active or done, whose `after:` tasks are not done, whose `writes:` overlap an active claim, or when `MAX_PARALLEL` claims are active. `done <id>` when the task is finished; every recorded verifier/reviewer/auditor PASS is then stale and must be re-run on the merged diff. `release <id>` for an interrupted task. Parallel runs multiply token use: the wall-time saving is not assumed, measure it.
