# Review note format

One file per version, `<project-dir>/work/pr-review/<id>/v<N>.md`; the same text is the PR comment. Headings and keys stay English; prose follows the language of the PR description. Keep the whole note under about 60 lines; long evidence goes in the finding's one line, not in paragraphs.

```
## sdkit PR review · PR #<id> · v<N>

head: <full sha>
base: <destination branch>
range: <a>...<b> (<delta since v<N-1> | full PR | full PR, branch was rewritten>)
risk: low|medium|high
isolation: fresh-subagent|main-session
VERDICT: PASS|BLOCK
SUMMARY: <n> blockers, <n> major, <n> minor open

### Summary
<at most 4 lines: what the PR does in the reviewer's words, and the single most important thing>

### Previous findings            (omit in v1)
| id | status | evidence |
|---|---|---|
| F1 | FIXED | <file:line or commit> |
| F2 | OPEN | <why it still holds> |
| F3 | REGRESSED | <what broke it again> |
| F4 | ACKNOWLEDGED | <where the author answered; stays open until the reviewer accepts> |

### New findings
| id | severity | where | issue | suggested fix |
|---|---|---|---|---|
| F5 | BLOCKER | path/file.go:42 | <what is wrong, one line> | <one line> |

### Checks
- scope: <the diff matches the description / extra or missing changes>
- tests: <new behaviour and error paths covered / gaps>
- contracts: <API, schema, config, docs kept in sync / not applicable>
- security: <result of the security pass, or not triggered>
- rules: <project rules and known pitfalls: clean / violations are findings>

### Not reviewed
<files or areas skipped (generated, vendored, too large) and why; "nothing" when complete>

---
Review v<N> of <N>. Next review: `/pr-review <id>`. A PASS is not an approval; the merger decides.
```

Rules:
- `VERDICT: BLOCK` iff any BLOCKER is OPEN or REGRESSED; the `SUMMARY` counts open findings (earlier and new) and must match the tables.
- Severity is `BLOCKER|MAJOR|MINOR` as in the `reviewer` role. The `security-auditor` scale maps onto it: CRITICAL and HIGH are BLOCKER, MEDIUM is MAJOR, LOW is MINOR. Ids are `F<n>`, assigned once per PR across all versions, never reused or renumbered.
- A status is exactly one of `FIXED|OPEN|REGRESSED|ACKNOWLEDGED`. `FIXED` needs evidence the reviewer can point at; "the author said so" is `ACKNOWLEDGED`.
- Empty section: write `none`, do not delete the heading (the format is the contract).
