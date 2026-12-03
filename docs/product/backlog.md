# Product backlog

Owned by the `product-manager` agent.

**Status: not yet derived.** The backlog will be derived from `feature-catalog.md` once the product owner has marked its Decision column. Until then, the catalogue is the single source of candidate features, priorities, dependencies and open questions. Do not start `/feature` runs from this file before that approval.

When the backlog is derived, each row will reference a catalogue ID. Its `F-NNN` feature ID is added when `/feature` creates the folder.

## Proposed MVP delivery order (pending approval)

This is the MVP from `feature-catalog.md` (45 items) in dependency order, grouped into milestones that each end with a demo. Revised for the multi-tenant SaaS pivot (ADR-0004, ADR-0005, ADR-0006): the tenancy foundation comes first in M1, because every later feature is built and tested inside a tenant and behind an entitlement.

| # | Catalogue ID | Feature | Milestone |
|---|---|---|---|
| 1 | COR-01 | Tenant model and data isolation (needs ADR-0004 and ADR-0005 accepted) | M1 Multi-tenant foundation |
| 2 | COR-02 | Tenant resolution (needs Q28 for the platform domain, Q33 for identity) | M1 |
| 3 | COR-03 | Platform operator console (needs Q33) | M1 |
| 4 | COR-04 | Plans and module entitlements (early, so that every later feature registers with a module or sub-entitlement) | M1 |
| 5 | COR-05 | Tenant registry and provisioning | M1 |
| 6 | ADM-01 | Tenant back-office access | M1 |
| 7 | COR-06 | Shared Contact (Party) | M1 |
| 8 | PLT-02 | Tenant settings | M1 |
| 9 | PLT-05 | Storefront localisation | M1 |
| 10 | PLT-03 | Branding basics | M1 |
| 11 | CAT-01 | Product management | M2 Catalogue, stock and content |
| 12 | CAT-02 | Category management | M2 |
| 13 | CAT-03 | Product images | M2 |
| 14 | PLT-15 | Product type and fulfilment framework | M2 |
| 15 | PLT-16 | Physical product type | M2 |
| 16 | INV-01 | Stock levels | M2 |
| 17 | INV-02 | Stock adjustments and movement history | M2 |
| 18 | CMS-01 | Static content pages | M2 |
| 19 | CMS-03 | Navigation menus | M2 |
| 20 | LRN-01 | Course builder | M2 |
| 21 | LRN-02 | Text and file lessons | M2 |
| 22 | LRN-03 | Video lessons (blocked by Q21) | M2 |
| 23 | ASM-01 | Question bank (objective types) | M2 |
| 24 | ASM-06 | Quiz and exam builder | M2 |
| 25 | ASM-07 | Quizzes in courses | M2 |
| 26 | CUS-01 | End-user accounts | M3 Buy |
| 27 | SF-02 | Category and product listing | M3 |
| 28 | SF-03 | Product detail page | M3 |
| 29 | SF-01 | Home page | M3 |
| 30 | SF-04 | Shopping cart | M3 |
| 31 | SHP-01 | Flat shipping fee | M3 |
| 32 | INV-03 | Stock reservation with expiry | M3 |
| 33 | SF-05 | Checkout and order placement | M3 |
| 34 | PAY-01 | Payment records and status | M3 |
| 35 | PLT-09 | Payment method configuration (blocked by Q3) | M3 |
| 36 | PAY-02 | Online payment gateway (blocked by Q3) | M3 |
| 37 | ORD-01 | Back-office order list and detail | M4 Fulfil and learn |
| 38 | ORD-02 | Order and line status workflow | M4 |
| 39 | ORD-03 | My orders | M4 |
| 40 | LRN-05 | Course purchase and enrollment | M4 |
| 41 | LRN-07a | Manual enrollment (the access path for tenants without Commerce) | M4 |
| 42 | ADM-04 | Order confirmation and access email | M4 |
| 43 | LRN-06 | My courses and course player | M4 |
| 44 | ASM-08 | Attempts and auto-grading | M4 |
| 45 | PLT-12 | Tenant templates and demo data packs | M4 |

### Milestone demos

- **M1 Multi-tenant foundation**: the operator signs in to the console, creates tenant A (Commerce, CMS, Learning, Assessment) and tenant B (Learning, Assessment), and each tenant admin accepts the invitation and signs in to their own back office. Each back office shows only its entitled modules, and neither tenant can reach the other's data. Cross-tenant isolation tests run in the quality gate from here on.
- **M2 Catalogue, stock and content**: tenant A has products, stock, pages, menus and a course with a quiz. Tenant B has a course with a quiz, and no Commerce or CMS screens.
- **M3 Buy**: a customer of tenant A places and pays a mixed order.
- **M4 Fulfil and learn**: the four MVP staging runs in `feature-catalog.md` pass (mixed order end to end, manual enrollment in tenant B, isolation, operator creates a third tenant and changes its plan).

Items with no dependency on each other can run in parallel: for example PLT-05 and PLT-03 alongside COR-06; the content features (18–25) alongside the stock features (16–17); and ORD-03 alongside LRN-05 and LRN-07a. The only item removed from the previous list is PLT-01 (tenant feature switches), which moved to R2 because COR-04 now does its MVP job.
