---
name: architecture
description: Writes docs/features/<ID>/architecture.md, the technical design for an approved requirements doc in the Laravel Go Corevia app. Covers models, migrations, routes and handlers, validation, jobs and workflows, Inertia pages, policies, the AC→test plan and the task breakdown. Use for stage 2 of the delivery workflow or /architecture.
argument-hint: "F-NNN"
---

# Stage 2: Technical design

**Input**: `docs/features/<ID>/requirements.md` (must be `status: approved`), `docs/architecture/overview.md`, and ADRs.
**Output**: `docs/features/<ID>/architecture.md`, from `docs/templates/architecture.md`, with `status: draft`.

## Procedure

1. Read the requirements fully. List each AC and BR. Every one must be addressed by the design.
2. Locate the framework docs with `.agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`, then read `<docs>/documentation.md` and every guide you will rely on (models, migrations, routing, validation, authorization, queues, workflows, inertia, testing…). Cite the guide file next to the decision when it is not obvious.
3. Study the existing code: `bootstrap/app.go`, `routes/`, sibling handlers and models. Reuse patterns. Do not invent new layers.
4. Fill every template section:
   - **Data model**: money as integer minor units. Name indexes and unique constraints. Migrations are forward-only and registered in `migrations.All`.
   - **HTTP surface**: resource-oriented handlers (`Index/Show/Create/Store/Edit/Update/Destroy`). Use a sub-resource package for anything else.
   - **Background work**: pick the lightest tool that is correct (`task.Run` < `r.Background` < job < durable workflow). Explain idempotency and retries.
   - **Security**: list the policy for every route that touches user-owned data.
   - **Test plan**: every AC maps to at least one named test. Unmapped AC = incomplete design.
   - **Task breakdown**: small ordered tasks T-n. Each one names its ACs and can be verified on its own. Typical order: migration + model + factory → handler + routes + validation → policy → jobs/workflows → page → tests are part of each task, not a final task.
5. Make a decision with system-wide impact (new infra, a pattern every feature will copy, a dependency) into an ADR from `docs/templates/adr.md`, and link it from `docs/architecture/overview.md`.
6. Gaps or contradictions in the requirements go in your final report. Do not silently resolve them.

## Quality checklist

- [ ] Every AC appears in the test plan, and every BR appears somewhere in the design.
- [ ] No framework API that you did not verify in the installed docs.
- [ ] No speculative abstraction: no repository, service interface, or generic helper without a second caller.
- [ ] Migrations are safe on a populated table (defaults, nullable columns, no destructive changes).
- [ ] Tasks are small enough that each could be one commit.
