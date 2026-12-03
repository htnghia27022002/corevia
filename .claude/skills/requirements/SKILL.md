---
name: requirements
description: Writes or revises docs/features/<ID>/requirements.md for the Corevia app. Covers user stories, Given/When/Then acceptance criteria with IDs, business rules, NFRs and open questions. Use for stage 1 of the delivery workflow or when the user runs /requirements.
argument-hint: "F-NNN | <feature idea>"
---

# Stage 1: Requirements

**Input**: the feature idea, `docs/product/vision.md`, and existing features in `docs/features/`.
**Output**: `docs/features/<ID>/requirements.md`, from `docs/templates/requirements.md`, with `status: draft`.

## Procedure

1. Read `docs/product/vision.md` (actors, glossary) and skim related features, so you don't contradict or duplicate them.
2. Read the codebase surface the feature touches (`models/`, `routes/`, `resources/js/pages/`), so you describe the real current behaviour. Only what exists, not how to build it.
3. Copy the template and fill every section. Delete the hint lines.
4. When the idea is vague, write down the most reasonable assumption. Mark it `(assumption)` and add a Q-n for it. Do not stall.
5. When revising after feedback, update in place, answer the Q-n rows, and keep the existing IDs stable. Never renumber ACs.

## Quality checklist (all must be true)

- [ ] Every user story has at least one AC. Every AC has a unique ID `AC-<story>.<n>`.
- [ ] Every AC is a single observable behaviour in Given/When/Then that a feature test can assert (HTTP status, page/props, DB row, queued job, email sent…). Ban vague words such as "fast", "easy to use" or "reasonable" unless they come with a number.
- [ ] Unhappy paths are covered: validation errors, unauthenticated, unauthorised (another user's resource), empty states, duplicates and concurrency where relevant.
- [ ] Money, stock, and order or payment state rules are explicit as BR-n (rounding, currency, when stock is reserved or released, idempotency).
- [ ] Out-of-scope is explicit.
- [ ] Every open question that blocks design is listed as Q-n.
- [ ] Priorities use MoSCoW. At least one Must.

Update `docs/product/vision.md` (glossary) when you introduce a domain term.
