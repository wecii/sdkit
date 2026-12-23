# What a PR review looks at

Standard review, in this order. Findings need `file:line`; do not pad with what the linter or `sdkit verify` already catches.

1. **Intent.** Read the description (and the linked spec or ticket when it names one). Does the diff do that, nothing more, nothing less? Unrelated changes and missing parts are findings.
2. **Correctness.** Logic, off-by-one, nil/empty handling, error paths that swallow or mis-wrap errors, concurrency, resource cleanup, time and encoding.
3. **Project rules and pitfalls.** `<project-dir>/project.md`, `rules/`, `known-pitfalls.md`: naming, layering, error handling, context passing.
4. **Tests.** New behaviour and each new error path have a test that would fail without the change; tests assert behaviour, not implementation; no deleted or weakened test without a reason in the PR.
5. **Contracts and compatibility.** API, schema, migrations, config and env keys, CLI flags, public types: changed with their docs and consumers, backwards compatibility stated.
6. **Security** (always a quick look; the `security-auditor` role when triggered): secrets, authz, input handling, injection, unsafe deserialisation, dependency additions.
7. **Maintainability.** Only what will hurt: duplicated logic that already has a helper, leftover debug code, TODOs without owner, surprising complexity.
8. **Size and shape.** A PR too large to review properly is itself a finding (MINOR) with a suggested split; list what was not reviewed.

Severity: BLOCKER = wrong behaviour, data loss, security hole, broken contract or build; MAJOR = likely bug, missing test for a changed path, rule violation; MINOR = small risk or clarity.
