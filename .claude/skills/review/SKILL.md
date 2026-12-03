---
name: review
description: High-signal code review of a feature's changes in the Corevia app before QA. Checks the diff against the approved design, AGENTS.md/CLAUDE.md rules (including English-only), and for real bugs, security, performance and data-integrity issues. Validates each finding before reporting, then writes docs/features/<ID>/review.md with an APPROVE / REQUEST_CHANGES verdict. Use for stage 3b of the delivery workflow or /review.
argument-hint: "F-NNN [base-ref]"
---

# Stage 3b: Code review

Adapted from Anthropic's `code-review` plugin and `engineering/code-review` skill (see `.claude/third_party/README.md`).

**Input**:
- the diff of the feature: `git diff <base>...HEAD` plus the uncommitted changes (`git diff HEAD`). `<base>` defaults to `origin/main`, or the merge base with the default branch.
- `architecture.md`, `implementation.md`, `AGENTS.md`, and `CLAUDE.md`.

**Output**: `docs/features/<ID>/review.md` from `docs/templates/review.md`.

## Procedure

1. List the changed files and read the full diff. Read the whole touched function or file when the diff alone is ambiguous.
2. Summarise the change in 2–3 sentences, and compare it to `architecture.md`. Any undocumented deviation is a finding, unless it is logged in `implementation.md`.
3. Review in four passes, and only flag issues **in the changed code**:
   - **Rules**: clear violations of `AGENTS.md`/`CLAUDE.md` where you can quote the rule. Examples: non-English code, comments or docs; a speculative abstraction; a non-resource handler verb; money stored as a float; a non-forward-only migration.
   - **Correctness**: code that will not compile, logic that is wrong for every input, unhandled errors, race conditions or double-processing in jobs and workflows, missing transactions around multi-row state changes, and off-by-one errors.
   - **Security**: missing `auth.Authorize` or policy checks (IDOR), trusting client-supplied prices or totals, mass assignment through bound structs, injection through raw SQL, secrets in code, unescaped HTML.
   - **Performance and data**: N+1 queries (missing eager loading), unbounded queries without pagination, missing indexes for new lookups, migrations that lock or rewrite large tables.
4. **Validate every candidate finding** before reporting it. Re-read the code and confirm that the issue is real and introduced by this change. Drop the finding when:
   - it is pre-existing;
   - it is a style nit a linter catches;
   - it is speculative and depends on unknown inputs;
   - it is already silenced deliberately.

   False positives waste the developer's time.
5. Rate each surviving finding:
   - **critical**: must fix (bug, security, data loss, rule violation);
   - **major**: should fix before merge;
   - **minor**: optional.
6. **Verdict**:
   - `REQUEST_CHANGES` when there is any critical or major finding;
   - otherwise `APPROVE`.

   Set the frontmatter `status:` to `approved` or `changes-requested`.

## Rules

- Do not edit application code or tests. Report the problem, the location (`file:line`) and a concrete fix.
- Do not re-run the linter or style checks that `scripts/verify.sh` already covers. Assume the developer ran it, but do note it in the report if `implementation.md` shows a red verify.
- When there are no findings, say "No issues found. Checked rules, correctness, security and performance."
