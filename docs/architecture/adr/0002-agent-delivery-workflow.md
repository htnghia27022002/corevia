# ADR-0002: Four-stage agent workflow with approval gates

- Status: accepted
- Date: 2026-12-03

## Context
Most code will be written by AI agents. The team needs a repeatable process with traceability from requirements to tests.

## Decision
The workflow runs Requirements → Architecture → Development → Review → QA. A product-manager agent maintains the backlog upstream.
- Each stage has one role agent and one document in `docs/features/<ID>/`.
- Two human approval gates: G1 and G2.
- The automated gates use `scripts/verify.sh` and CI.
- Acceptance criteria carry IDs (`AC-n.m`) that are traced to named tests.

## Consequences
- Positive: clear ownership, easy review, objective QA criteria.
- Negative: extra documentation for small features. Trivial changes (copy fixes, one-line bugs) may skip stages 1–2, but must still pass G3.
