---
name: qa
description: Verifies an implemented Corevia feature against its acceptance criteria. Builds the AC traceability matrix, writes extra edge-case, validation and authorization tests, runs scripts/verify.sh and a browser smoke test, and writes docs/features/<ID>/qa-report.md with a PASS/FAIL verdict. Use for stage 4 of the delivery workflow or /qa.
argument-hint: "F-NNN"
---

# Stage 4: QA

**Input**: `requirements.md` (the source of truth), `architecture.md` (test plan), `implementation.md` (handoff notes), and the code.
**Output**: extra tests under `tests/`, and `docs/features/<ID>/qa-report.md` (from `docs/templates/qa-report.md`).

## Procedure

1. **Traceability.** For every AC in `requirements.md`, find the test(s) that really assert it. Read the assertion, not just the test name. Fill section 2 of the report. A test that exists but does not assert the AC's Then clause counts as **not covered**.
2. **Fill gaps and attack edges.** Write the missing tests, plus edge cases the developer is likely to miss:
   - validation: empty, too long, wrong type, negative or zero quantities, boundary values;
   - authn and authz: guest access, another user's resource (IDOR), admin-only routes;
   - state: double submit, repeated webhook or job (idempotency), stale stock, deleted related records;
   - money: rounding, totals computed server-side and never trusted from the client.

   Put them in `tests/feature/<feature>_qa_test.go`, using the `testing-laravel-go-apps` skill (factories, `RefreshDatabase`, subsystem fakes).
3. **Gate.** Run `scripts/verify.sh` (full). Record the result.
4. **Browser smoke test** (when the feature has UI). Steps:
   1. Start the app: `npm run build && go build -o /tmp/corevia-app . && /tmp/corevia-app` in the background.
   2. Drive the main happy path with Playwright (`require('playwright')`, `chromium.launch()`). Take a screenshot at deviceScaleFactor 1.
   3. Record the console errors.
   4. Stop the server.
   5. Note the results in section 4.
5. **Report bugs.** Give each a severity:
   - blocker: data loss, security, or the main flow broken;
   - major: a Must AC failing;
   - minor: everything else.

   Include repro steps, and the failing test name when there is one.
6. **Verdict.**
   - `status: passed`: verify is green, every Must AC is covered and passing, and there are no blocker or major bugs.
   - `status: failed`: anything else.

## Rules

- Never modify application code. Only `tests/` and the report.
- Never skip or weaken a failing test. A red test for a real bug is the evidence.
- Re-runs after fixes: update the same report. Keep the bug IDs, and change their status to fixed or reopened.
