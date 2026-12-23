# Plan gate (runs before the proposal is written)

Purpose: the user sees and edits everything that is about to be written into the proposal, while changing it is still cheap.
Nothing is proposed until the user approves the whole plan. The plan lives in `<project-dir>/work/<slug>/plan.md` (personal, gitignored);
`proposal.md` and `tasks.md` are written from it and must match it.

## Inputs
The task brief and the proposed risk label (from the `analyst`; the gate confirms it), the analyst's gaps with their defaults, the explore findings, and for `medium`/`high` the `engineer`'s draft
design, test strategy and task split. For `low` the orchestrator drafts all of it inline (no engineer run).

## plan.md sections
1. **Scope**: goal, in scope, explicit non-goals.
2. **Assumptions and open questions**: each with the default and what breaks if wrong; the analyst's `GAPS` and `ASSUMPTIONS` land here, with its suggested default.
3. **Definition of Done**: one line per item, `D<n>: <testable condition> | Verified by: <unit test|integration test|manual check|none: reason>` (see `rules/test-first.md`). The `D<n>` ids are what `sdkit plan parity` compares.
4. **Design**: chosen approach; rejected alternatives in one line each; ADR needed? `high`: the race/ordering scenario.
5. **Execution plan**: tasks with `writes:` / `after:` / `role:` / `size:` (format in `parallel.md`; sizing in `model-routing.md`, read it now), the waves, which tasks run in parallel and why or why not, and which roles are spawned.
6. **Cost shape**: size (S/M/L), number of agent runs by tier (from the task sizes), what is skipped for this risk label. No invented token numbers.
7. **Risks and rollout**: what could go wrong, release constraints, what the user must do after merge.
8. **Decision log**: every change the user makes at this gate, one line each.

## Asking (one gate, one round, back to back)
Use the host's question tool (`AskUserQuestion` in Claude Code, a plain numbered question elsewhere). The gap questions of the analyst are **not** asked at intake: they arrive here, with every other open decision, in a single round. Build the whole question list first, then ask it without stopping to re-plan between questions; the host tool takes at most 4 questions per call, so make the next call right away until the list is done. Apply the answers only once the round is over.
Each question quotes the section text it is about, offers `Approve` / concrete alternatives, and the user can always answer free-form.
Never ask what the code or the task already answers; put a recommended option first (an analyst gap's suggested default is that option).

- **One decision per question.** If a question contains "and", "or whether" or a second condition, split it. A DoD item, an assumption, a design choice, a task split and a size are each their own question; never fold a nested question into the option text ("approve, but also decide X").
- **Ask everything you can think of.** Before the round, list every decision the plan hides: each analyst gap and open assumption, each DoD item's Verified-by, each rejected alternative, ordering and rollback, error and empty cases, what is out of scope, who runs the post-merge steps. Ask them all in this one round; a question asked now costs a line, an answer missing at verify costs a retry. Skip only what the code or the task already answers.
- **Order from the root.** The risk label and profile come first (the user confirms or overrides what the analyst proposed), then the decisions that change the others (scope, design), then the ones that depend on them (DoD, tasks, sizes). A question that depends on an earlier answer says which, and states the default it assumes; if the earlier answer differs, adjust it during propagation instead of asking again, and re-ask only when the consequence is not obvious.
- **Name each question.** The `header` is the item (`Risk`, `G2 cache TTL`, `D3 retry`, `A2 assumption`), the text says what changes if the answer differs.

What the round covers, by risk label:

| Risk | Sections asked in the round |
|---|---|
| `low` | risk label, 1, 3 and 5 (the analyst's gaps and assumptions are folded into 1 and 3), then the final confirmation |
| `medium` | risk label, 1+2, 3 (DoD and test strategy, item by item), 5+6, then the final confirmation |
| `high` | risk label, 1+2, 3, 4 (design, race scenario), 5+6, 7, then the final confirmation |

If the answers open a new decision the first round could not know (a different design, a new gap), ask only that, in one short follow-up, before the final confirmation.

## Updating
- After the round, apply every answer to `plan.md` and log each in section 8.
- **Propagate**: a change to the DoD re-checks the test strategy and the task split; a change to the design re-checks the DoD and tasks; a scope change re-checks everything. Tell the user which sections you adjusted as a consequence and re-ask only if the consequence is not obvious.
- Show only the changed and consequence sections again, not the whole plan.
- The user may say "update the plan" at any later point (during implementation or verification). Re-run only the affected rounds, then update `proposal.md`/`tasks.md` to match instead of editing around them.

## Final confirmation
Show the compact summary: scope in one line, DoD list with Verified-by, task waves, roles, risks. Ask exactly:
`Approve and propose` / `Edit a section` (name it) / `Stop here`. Only `Approve and propose` continues: then open the task (`<sdd> start`, `sdkit state <slug> init`) and write the proposal.

## After propose
Run `sdkit plan parity plan.md proposal.md tasks.md`: it compares the DoD (id, text, Verified-by) with plan section 3 and the tasks with section 5. Report any difference to the user and fix it or update the plan; never leave them silently different.
