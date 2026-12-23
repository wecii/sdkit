# Incremental review

The note directory is the memory: `<project-dir>/work/pr-review/<id>/v1.md, v2.md, ...` (personal, not committed; `work/` is git-ignored). `sdkit pr notes <id>` names the next version and the previous note.

**Range.**
- v1: `git diff origin/<destination>...<head>`.
- vN: `<previous head>...<head>` when `git merge-base --is-ancestor <previous head> <head>` succeeds. If not (force push or rebase), or the previous head is unknown to this clone, use the full PR range and write `branch was rewritten` in `range:`; every previous finding is then re-checked against the current code by file and symptom, not by line number.
- The destination branch moving on (merge from it) shows up in the delta; ignore hunks that are only the merge, review what the author's own commits changed (`git log --no-merges <previous head>..<head>`).

**Previous findings** are the input of the next version, not history: the `reviewer` gets the previous note as `PRIOR:` and reports each finding FIXED, OPEN or REGRESSED with evidence. Findings keep their id and severity; a changed severity is written in the evidence column.

**No new findings, all earlier ones FIXED:** `VERDICT: PASS` with a three-line summary. Still post it; the author is waiting for it.

**Notes from a different machine** do not exist here: with no previous note this is v1 even if the PR has earlier review comments. Read those comments (step 4) and mark findings they already raised as `ACKNOWLEDGED` instead of repeating them.
