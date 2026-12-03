# Features

Each feature has a folder `F-NNN-slug/` (e.g. `F-001-product-catalog/`) containing:

| File | Stage | Author |
|---|---|---|
| `requirements.md` | 1. Requirements | business-analyst |
| `architecture.md` | 2. Architecture | tech-architect |
| `implementation.md` | 3. Development | developer |
| `review.md` | 3b. Code review | code-reviewer |
| `qa-report.md` | 4. QA | qa-engineer |

Each file's status lives in its `status:` frontmatter field. `/feature F-NNN` reads these fields to decide the next stage.

## Index

| ID | Feature | Stage | Status |
|---|---|---|---|
| [F-001](F-001-tenant-isolation/) | Tenant model and data isolation (catalogue COR-01) | 1. Requirements | draft, revised 2026-12-03 for database per tenant (ADR-0008); awaiting G1 (blocked by Q-1; Q-11 decided at G1; Q-12 needed before stage 2) |
