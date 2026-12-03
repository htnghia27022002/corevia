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
| [F-001](F-001-tenant-isolation/) | Tenant model and data isolation (catalogue COR-01) | 3. Development | architecture approved at G2 on 2026-12-03; F-001a spikes T-1 to T-10 done (all confirmed or resolved); T-11 to T-32 next |
