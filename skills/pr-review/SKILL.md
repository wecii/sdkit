---
name: pr-review
description: Reviews an opened pull request by number (/pr-review <id>). Incremental across reviews - each run is a numbered version (v1, v2, ...) kept in <project-dir>/work/pr-review/<id>/, a later version reviews only what changed since the previous head and marks every earlier finding FIXED, OPEN or REGRESSED - and ends with one comment in a fixed format posted on the PR. Use when someone opened a PR and asks for a review, or after the author pushed fixes to a PR that was reviewed before.
license: MIT
metadata:
  author: spec-driven-kit
  version: "1.0"
---

Reviews a PR the way a careful colleague would, and remembers what it said last time. PR access is `sdkit pr show|comment|notes` (host from `PR_HOST`; Bitbucket, GitHub, GitLab). `<kit>`, fresh subagents and asking the user: `spec-driven-dev/references/hosts.md`.

**Rules that never bend.** (1) Read-only on the code: this skill never edits, commits or pushes the PR branch. (2) The review is evidence for the human: a PASS is not approval, the person who merges decides. (3) Every finding points at `file:line` in the PR head; no pointer, no finding. (4) An earlier finding is never dropped silently: each one gets a status in the next version. (5) Notes and posted comment are the same text (`references/format.md`); post once per version, never edit or delete an earlier comment. (6) A host without fresh subagents says so and reviews in the main session, marking the note `isolation: main-session`.

Argument: the PR number (digits only). Anything else: ask for the number and stop.

## Steps

Print `[sdkit] pr-review - Step <n>/6: <name> - started|done` per step.

1. **Locate.** `sdkit pr notes <id>` gives the notes directory, the next version `vN` and the previous note (or `none`). `sdkit pr show <id>`: title, author, state, source and destination branch, head sha, description. A PR that is not open: tell the user and ask before going on. Read `head:` of the previous note's header.
2. **Fetch.** `git fetch origin <source> <destination>` (read-only). Compute the review range (`references/incremental.md`): v1 is `origin/<destination>...<head>`; vN is `<previous head>...<head>` when that sha is still an ancestor of the head, else the full range with a note that the branch was rewritten. Same head as the previous version: say "nothing new", offer only a re-check of OPEN findings, and ask before posting anything.
3. **Review** (`references/checklist.md`). One `reviewer` role in a fresh subagent with a handoff (`RANGE:`, `PRIOR:` = previous note, `READ:` project files and the PR description). Add `security-auditor` when the diff touches auth, secrets, input parsing, SQL, shell or deserialisation, or the PR is labelled high risk. On v2+ also run one whole-PR pass over `origin/<destination>...<head>` for effects outside the delta (renamed callers, removed tests, changed contracts) and report only what the delta review could not see.
4. **Reconcile.** Merge the role answers into the note: previous findings with their status, new findings with the next free `F<n>` (ids are never reused), the checklist results, what was not reviewed and why. Read the PR's existing comments (`sdkit pr show --comments <id>`) and mark a finding `ACKNOWLEDGED` when the author or a reviewer already answered it there.
5. **Write.** Write `<notes dir>/v<N>.md` in the format of `references/format.md`. Show the user a short summary (verdict, counts, what changed since the last version) before step 6.
6. **Post.** Ask the user to confirm, then `sdkit pr comment <id> <notes dir>/v<N>.md` and print the comment URL. On refusal keep the note and say it was not posted. A failed post keeps the note too; report the error and the command to retry.
