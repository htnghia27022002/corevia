---
feature: F-XXX-slug
title: <Feature name>
stage: architecture
status: draft            # draft | approved
owner: tech-architect
requirements: ./requirements.md
updated: YYYY-MM-DD
---

# <F-XXX> <Feature name> — Technical design

## 1. Solution summary
2–5 sentences: what is built, where it lives in the codebase, the main trade-offs.

## 2. Data model
### Models (`models/`)
| Model | Key fields | Relationships |
|---|---|---|

### Migrations (`database/migrations/`, forward-only, registered in `migrations.All`)
| File | Change | Indexes / constraints |
|---|---|---|

### Factories / seeders
-

## 3. HTTP surface
| Method | URI | Handler (package.Func) | Middleware / policy | Inertia page / response |
|---|---|---|---|---|

Input structs & validation rules (`validation-and-input`):
-

## 4. Background work
| Kind (task / job / workflow / listener / schedule) | Name | Trigger | Idempotent? | Retry |
|---|---|---|---|---|

## 5. Frontend (`resources/js/pages/`)
| Page | Props | Forms / actions |
|---|---|---|

## 6. Authorization & security
- Policies (`auth.Ability`):
- Risks (IDOR, double submit, race conditions, client-supplied prices…) and mitigations:

## 7. Design decisions
List the significant choices. Decisions with system-wide impact also get an ADR in `docs/architecture/adr/`.
| Decision | Rejected alternatives | Rationale |
|---|---|---|

## 8. Test plan (AC → test)
| AC | Test (file / function) | Kind (feature / job / unit) |
|---|---|---|
| AC-1.1 | tests/feature/<x>_test.go `TestX` | feature |

## 9. Task breakdown for the developer
Small, independently verifiable tasks, in implementation order.
- [ ] **T-1** — … (AC: AC-1.1)
- [ ] **T-2** — …

## 10. Approval
- [ ] Approved by the tech lead (set `status: approved`)
