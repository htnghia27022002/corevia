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
| [F-001](F-001-tenant-isolation/) | Tenant model and data isolation (catalogue COR-01) | 3b. Review | F-001a implemented (T-1 to T-32), verify green; code review and QA deferred by the product owner (2026-12-03) |
| [F-002](F-002-tenant-resolution/) | Tenant resolution through the central registry, with reserved host names (catalogue COR-02) | Done | QA passed 2026-12-04 (round 2, QA-BUG-1 fixed); AC-7.3 manual check on macOS/Windows browsers pending; not committed |
