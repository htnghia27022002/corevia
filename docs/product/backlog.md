# Product backlog

Owned by the `product-manager` agent.

**Status: not yet derived.** The backlog will be derived from `feature-catalog.md` once the product owner has marked its Decision column. Until then, the catalogue is the single source of candidate features, priorities, dependencies and open questions. Do not start `/feature` runs from this file before that approval.

When the backlog is derived, each row will reference a catalogue ID. Its `F-NNN` feature ID is added when `/feature` creates the folder.

## Proposed MVP delivery order (pending approval)

This is the MVP from `feature-catalog.md` (47 items) in dependency order, grouped into milestones that each end with a demo. Revised for the multi-tenant SaaS pivot (ADR-0004, ADR-0005, ADR-0006): the tenancy foundation comes first in M1, because every later feature is built and tested inside a tenant and behind an entitlement.

**Revision 2026-12-03 (ADR-0007, D21 and D22).** COR-25 "House tenant setup" is added to M1, right after ADM-01, so that our own staff work in a real tenant from the first milestone. No other item moves. Four M1 items carry more scope, which the business analyst should size before G1: COR-02 (reserved host names), COR-03 (console on the central domain with operator MFA, short sessions, optional IP allow-list and platform audit; MFA needs a library choice, ADR-0007 C1), COR-04 (public plan fields) and COR-05 (the single idempotent `ProvisionTenant` entry point and the full lifecycle status set). If COR-03 or COR-05 turns out too big for one pass, split it into `-a`/`-b` rows in the catalogue rather than dropping the extension points.

**Revision 2026-12-03 (D23, ADR-0008: central database plus one database per tenant).** New item COR-27 "Tenant schema rollout" is added to M1 right after COR-05, because from the first deploy there are several tenant databases (tenants A and B, the house tenant) that every release must migrate. COR-01 and COR-05 change in scope: COR-01 isolates tenants by database instead of row-level security, and COR-05 now creates and migrates the tenant's database. Both need ADR-0008 accepted, and COR-05 and COR-27 need Q44 (Postgres hosting for many databases) answered before the first real tenant. The F-001 requirements (tenant isolation) now follow D23 and include COR-27 as story US-24 in F-001a; F-001's Q-11, decided at G1, settles whether it stays there or runs as its own feature. If it stays, rows 1 and 6 ship together. No other item moves.

| # | Catalogue ID | Feature | Milestone |
|---|---|---|---|
| 1 | COR-01 | Tenant model and data isolation: one database per tenant, central registry (needs ADR-0004, ADR-0005 and ADR-0008 accepted) | M1 Multi-tenant foundation |
| 2 | COR-02 | Tenant resolution through the central registry, with reserved host names (needs Q28 for the platform domain, Q33 for identity) | M1 |
| 3 | COR-03 | Platform operator console on the central domain, with operator MFA (needs Q28, Q33, ADR-0007) | M1 |
| 4 | COR-04 | Plans and module entitlements, with public plan fields (early, so that every later feature registers with a module or sub-entitlement) | M1 |
| 5 | COR-05 | Tenant registry and provisioning: single idempotent entry point, lifecycle status set, creates and migrates the tenant database (needs Q44 before production) | M1 |
| 6 | COR-27 | Tenant schema rollout: migrate all tenant databases on deploy, version per tenant in the console, failures isolated | M1 |
| 7 | ADM-01 | Tenant back-office access | M1 |
| 8 | COR-25 | House tenant setup | M1 |
| 9 | COR-06 | Shared Contact (Party) | M1 |
| 10 | PLT-02 | Tenant settings | M1 |
| 11 | PLT-05 | Storefront localisation | M1 |
| 12 | PLT-03 | Branding basics | M1 |
| 13 | CAT-01 | Product management | M2 Catalogue, stock and content |
| 14 | CAT-02 | Category management | M2 |
| 15 | CAT-03 | Product images | M2 |
| 16 | PLT-15 | Product type and fulfilment framework | M2 |
| 17 | PLT-16 | Physical product type | M2 |
| 18 | INV-01 | Stock levels | M2 |
| 19 | INV-02 | Stock adjustments and movement history | M2 |
| 20 | CMS-01 | Static content pages | M2 |
| 21 | CMS-03 | Navigation menus | M2 |
| 22 | LRN-01 | Course builder | M2 |
| 23 | LRN-02 | Text and file lessons | M2 |
| 24 | LRN-03 | Video lessons (blocked by Q21) | M2 |
| 25 | ASM-01 | Question bank (objective types) | M2 |
| 26 | ASM-06 | Quiz and exam builder | M2 |
| 27 | ASM-07 | Quizzes in courses | M2 |
| 28 | CUS-01 | End-user accounts | M3 Buy |
| 29 | SF-02 | Category and product listing | M3 |
| 30 | SF-03 | Product detail page | M3 |
| 31 | SF-01 | Home page | M3 |
| 32 | SF-04 | Shopping cart | M3 |
| 33 | SHP-01 | Flat shipping fee | M3 |
| 34 | INV-03 | Stock reservation with expiry | M3 |
| 35 | SF-05 | Checkout and order placement | M3 |
| 36 | PAY-01 | Payment records and status | M3 |
| 37 | PLT-09 | Payment method configuration (blocked by Q3) | M3 |
| 38 | PAY-02 | Online payment gateway (blocked by Q3) | M3 |
| 39 | ORD-01 | Back-office order list and detail | M4 Fulfil and learn |
| 40 | ORD-02 | Order and line status workflow | M4 |
| 41 | ORD-03 | My orders | M4 |
| 42 | LRN-05 | Course purchase and enrollment | M4 |
| 43 | LRN-07a | Manual enrollment (the access path for tenants without Commerce) | M4 |
| 44 | ADM-04 | Order confirmation and access email | M4 |
| 45 | LRN-06 | My courses and course player | M4 |
| 46 | ASM-08 | Attempts and auto-grading | M4 |
| 47 | PLT-12 | Tenant templates and demo data packs | M4 |

### Milestone demos

- **M1 Multi-tenant foundation**: the operator signs in with MFA to the console on the central domain (tenant staff cannot), creates tenant A (Commerce, CMS, Learning, Assessment) and tenant B (Learning, Assessment), and each tenant admin accepts the invitation and signs in to their own back office. Each back office shows only its entitled modules, and neither tenant can reach the other's data, which lives in its own tenant database. Submitting the same provisioning request twice creates one tenant and one database, a deploy with a new migration updates every tenant database and the console shows each tenant's schema version, and a reserved subdomain such as `admin` is refused. The house tenant exists on its internal plan, and our staff sign in to it through the normal back office. Cross-tenant isolation tests run in the quality gate from here on.
- **M2 Catalogue, stock and content**: tenant A has products, stock, pages, menus and a course with a quiz. Tenant B has a course with a quiz, and no Commerce or CMS screens. The house tenant has the first marketing pages and an onboarding course, built with the same CMS and Learning features.
- **M3 Buy**: a customer of tenant A places and pays a mixed order.
- **M4 Fulfil and learn**: the six MVP staging runs in `feature-catalog.md` pass (mixed order end to end, manual enrollment in tenant B, isolation, the operator creates a third tenant and changes its plan, the house tenant is isolated like any other, and a deploy migrates every tenant database with failures isolated).

Items with no dependency on each other can run in parallel: for example COR-25, PLT-05 and PLT-03 alongside COR-06; the content features (20–27) alongside the stock features (18–19); and ORD-03 alongside LRN-05 and LRN-07a. The only item removed from the earlier single-tenant list is PLT-01 (tenant feature switches), which moved to R2 because COR-04 now does its MVP job.

## After the MVP

The order of the later waves is in `feature-catalog.md`: R2, then R3, then **SS (self-service signup, SIGN-01–SIGN-12)** as the last planned wave, which starts only when the "platform is stable" criteria (Q42) hold (D22). Nothing in SS is pulled forward; its extension points are already inside COR-02, COR-04 and COR-05 (MVP) and COR-10 (R2). Because every signup gets its own database (D23), SS planning also needs an answer to Q46 (cost guard for tiny tenants).
