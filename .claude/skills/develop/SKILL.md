---
name: develop
description: Implements an approved technical design in the Laravel Go Corevia app task by task, test-first, keeping scripts/verify.sh green and logging progress in docs/features/<ID>/implementation.md. Also used to fix findings in review.md and bugs in qa-report.md. Use for stage 3 of the delivery workflow or /develop.
argument-hint: "F-NNN"
---

# Stage 3: Development

**Input**: `docs/features/<ID>/architecture.md` (must be `status: approved`), `requirements.md`, and `qa-report.md` when fixing bugs.
**Output**: code, tests, and `docs/features/<ID>/implementation.md` (from `docs/templates/implementation.md`).

## Procedure

1. Create or update `implementation.md` with `status: in-progress` and a row per task T-n.
2. Locate the framework docs (`.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`) and read the guide for each area before touching it. Load the matching `.agents/skills/*` skill.
3. For each task in order:
   1. Write the feature test(s) named in the test plan for the task's ACs. Run them and see them fail for the right reason (`go test ./tests/feature -run TestName -count=1`).
   2. Implement the minimum code to pass, following `AGENTS.md` conventions and matching sibling files.
   3. Run `scripts/verify.sh --go`. Fix until it is green.
   4. Tick the T-n checkbox in `architecture.md` and update its row in `implementation.md`.
4. Touched the frontend? Run the full `scripts/verify.sh` (types, lint, build).
5. Register new pieces in `bootstrap/app.go` (`migrations.All`, `jobs.All`, `workflows.All`, `listeners.All`, routes) as the docs require. Then run `go run . route:list` to confirm the routes.
6. Finish:
   1. Paste the summary of the last `scripts/verify.sh` run into `implementation.md`.
   2. Fill in "Handoff to QA".
   3. Set `status: done`.

## Fixing review findings

Read `review.md`. Fix every critical and major finding, or explain in `implementation.md` why one is wrong. Re-run verify, and set `status: done`. The reviewer then re-reviews.

## Fixing QA bugs

Read `qa-report.md`. For each bug, start from the QA-written failing test (do not edit it, unless it asserts something the requirements do not say, and then explain why in `implementation.md`). Fix the code, re-run verify, and note the fix per bug ID in `implementation.md`. Set `status: done` again. QA will re-run.

## Rules

- Never `t.Skip`, delete, or loosen an assertion to make CI green.
- Keep `gofmt` clean, and keep handlers lean. Put logic shared by two or more callers in `actions/`.
- No secrets in code or in `.env.example` values.
- When the design is wrong, stop and report back. Do not freelance a redesign.
