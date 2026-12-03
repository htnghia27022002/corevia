# Product backlog

Owned by the `product-manager` agent.

**Status: not yet derived.** The backlog will be derived from `feature-catalog.md` once the product owner has marked its Decision column. Until then, the catalogue is the single source of candidate features, priorities, dependencies and open questions. Do not start `/feature` runs from this file before that approval.

When the backlog is derived, each row will reference a catalogue ID. Its `F-NNN` feature ID is added when `/feature` creates the folder.

## Proposed MVP delivery order (pending approval)

This is the MVP from `feature-catalog.md` (51 items) in dependency order, grouped into milestones that each end with a demo. Revised for the multi-tenant SaaS pivot (ADR-0004, ADR-0005, ADR-0006): the tenancy foundation comes first in M1, because every later feature is built and tested inside a tenant and behind an entitlement.

**Revision 2026-12-03 (ADR-0007, D21 and D22).** COR-25 "House tenant setup" is added to M1, right after ADM-01, so that our own staff work in a real tenant from the first milestone. No other item moves. Four M1 items carry more scope, which the business analyst should size before G1: COR-02 (reserved host names), COR-03 (console on the central domain with operator MFA, short sessions, optional IP allow-list and platform audit; MFA needs a library choice, ADR-0007 C1), COR-04 (public plan fields) and COR-05 (the single idempotent `ProvisionTenant` entry point and the full lifecycle status set). If COR-03 or COR-05 turns out too big for one pass, split it into `-a`/`-b` rows in the catalogue rather than dropping the extension points.

**Revision 2026-12-03 (D23, ADR-0008: central database plus one database per tenant).** New item COR-27 "Tenant schema rollout" is added to M1 right after COR-05, because from the first deploy there are several tenant databases (tenants A and B, the house tenant) that every release must migrate. COR-01 and COR-05 change in scope: COR-01 isolates tenants by database instead of row-level security, and COR-05 now creates and migrates the tenant's database. Both need ADR-0008 accepted, and COR-05 and COR-27 need Q44 (Postgres hosting for many databases) answered before the first real tenant. The F-001 requirements (tenant isolation) now follow D23 and include COR-27 as story US-24 in F-001a; F-001's Q-11, decided at G1, settles whether it stays there or runs as its own feature. If it stays, rows 1 and 6 ship together. No other item moves.

**Revision 2026-12-03 (D24, decided 2026-12-03 with ADR-0009 accepted: per-tenant workers, queues and file storage, managed from the control plane).** The product owner asked that a problem in one tenant must not affect the other tenants, and that workers, queues and storage be visible and configurable per plan from the central side. Three new items join M1, and the MVP grows from 47 to 50:
- **COR-28** "Tenant infrastructure profile and plan limits" (row 7), right after COR-27, because it needs plans (COR-04) and provisioning (COR-05) and is the one place COR-29 and COR-30 read their limits from;
- **COR-29** "Per-tenant queue fairness, limits and circuit breaker" (row 8), straight after it, so that every job type built from M2 on already runs under per-tenant limits;
- **COR-30** "Per-tenant file storage with quota and usage metering" (row 14), just before PLT-03, because branding is the first feature that uploads files.

All three need ADR-0009 accepted before G2. COR-29 and COR-30 also need Q50 and Q51 answered before G1, and the default numbers of Q47 before the first real tenant. If the MVP must shrink, COR-30 is the first of the three to move to early R2a; COR-28 and COR-29 should not move. The new R2 items (COR-31 failed jobs, COR-32 queue monitoring) and the R3 items (COR-33 dedicated lane, COR-34 dedicated bucket) do not change this order. Every other item keeps its relative position, and row numbers from 7 on shift.

**Revision 2026-12-03 (D25, ADR-0010: NATS JetStream is the production queue backend).** The product owner chose NATS JetStream, which supersedes the Laravel Cloud managed-queue and SQS choices of ADR-0006 and ADR-0009. The framework has no NATS driver, so a new M1 item joins the MVP, which grows from 50 to 51:
- **COR-36** "NATS JetStream queue driver, cluster and critical-job outbox" (row 8), **right before COR-29**, because COR-29 builds its per-tenant limits on COR-36's tenant subjects and exact per-tenant counts. COR-36 does not depend on COR-28, so it can run alongside it once COR-01 and COR-27 are done.
- **The critical-job outbox is in COR-36, not COR-29**: it mitigates the single point of failure that D25 creates, so it ships with the backend; and COR-29 is already the largest M1 item. If COR-36 is too big for one pass, it splits into COR-36a (driver, tenant suffix, CI job, infrastructure-as-code), which stays before COR-29, and COR-36b (outbox, monitoring, runbooks), which runs alongside COR-29 and must be done before the first production deploy.
- **Changed dependencies**: COR-29 depends on COR-36. COR-31 (R2) no longer depends on the Laravel Cloud failed-jobs dashboard (ADR-0009 B13 is removed). COR-32 (R2) reads queue depth from the driver.
- **Before COR-36 reaches G2**: the ADR-0010 spike (about 3 to 5 days) and the tech lead's confirmation of the ADR-0010 design. **Before the first production deploy**: Q52 (can Laravel Cloud reach NATS and scale workers; if not, Kubernetes earlier or Cloud queues until the move) and Q53 (managed or self-hosted NATS, and its cost). Neither blocks F-001a or COR-36's G1.

Row numbers from 8 on shift by one. Every other item keeps its relative position.

| # | Catalogue ID | Feature | Milestone |
|---|---|---|---|
| 1 | COR-01 | Tenant model and data isolation: one database per tenant, central registry (needs ADR-0004, ADR-0005 and ADR-0008 accepted) | M1 Multi-tenant foundation |
| 2 | COR-02 | Tenant resolution through the central registry, with reserved host names (needs Q28 for the platform domain, Q33 for identity) | M1 |
| 3 | COR-03 | Platform operator console on the central domain, with operator MFA (needs Q28, Q33, ADR-0007) | M1 |
| 4 | COR-04 | Plans and module entitlements, with public plan fields (early, so that every later feature registers with a module or sub-entitlement) | M1 |
| 5 | COR-05 | Tenant registry and provisioning: single idempotent entry point, lifecycle status set, creates and migrates the tenant database (needs Q44 before production) | M1 |
| 6 | COR-27 | Tenant schema rollout: migrate all tenant databases on deploy, version per tenant in the console, failures isolated | M1 |
| 7 | COR-28 | Tenant infrastructure profile and plan limits: plan defaults, per-tenant overrides, shown in the console (needs ADR-0009; Q47 numbers before production) | M1 |
| 8 | COR-36 | NATS JetStream queue driver, cluster and critical-job outbox: `support/natsq`, tenant queue suffix, infrastructure-as-code, monitoring, runbooks, CI against a real nats-server (needs the ADR-0010 spike and design confirmed before G2; Q52 and Q53 before production) | M1 |
| 9 | COR-29 | Per-tenant queue fairness, limits and circuit breaker (needs ADR-0009, ADR-0010, COR-36, Q50) | M1 |
| 10 | ADM-01 | Tenant back-office access | M1 |
| 11 | COR-25 | House tenant setup | M1 |
| 12 | COR-06 | Shared Contact (Party) | M1 |
| 13 | PLT-02 | Tenant settings | M1 |
| 14 | PLT-05 | Storefront localisation | M1 |
| 15 | COR-30 | Per-tenant file storage on the tenant prefix, with quota and usage metering (needs ADR-0009, Q51) | M1 |
| 16 | PLT-03 | Branding basics | M1 |
| 17 | CAT-01 | Product management | M2 Catalogue, stock and content |
| 18 | CAT-02 | Category management | M2 |
| 19 | CAT-03 | Product images | M2 |
| 20 | PLT-15 | Product type and fulfilment framework | M2 |
| 21 | PLT-16 | Physical product type | M2 |
| 22 | INV-01 | Stock levels | M2 |
| 23 | INV-02 | Stock adjustments and movement history | M2 |
| 24 | CMS-01 | Static content pages | M2 |
| 25 | CMS-03 | Navigation menus | M2 |
| 26 | LRN-01 | Course builder | M2 |
| 27 | LRN-02 | Text and file lessons | M2 |
| 28 | LRN-03 | Video lessons (blocked by Q21) | M2 |
| 29 | ASM-01 | Question bank (objective types) | M2 |
| 30 | ASM-06 | Quiz and exam builder | M2 |
| 31 | ASM-07 | Quizzes in courses | M2 |
| 32 | CUS-01 | End-user accounts | M3 Buy |
| 33 | SF-02 | Category and product listing | M3 |
| 34 | SF-03 | Product detail page | M3 |
| 35 | SF-01 | Home page | M3 |
| 36 | SF-04 | Shopping cart | M3 |
| 37 | SHP-01 | Flat shipping fee | M3 |
| 38 | INV-03 | Stock reservation with expiry | M3 |
| 39 | SF-05 | Checkout and order placement | M3 |
| 40 | PAY-01 | Payment records and status | M3 |
| 41 | PLT-09 | Payment method configuration (blocked by Q3) | M3 |
| 42 | PAY-02 | Online payment gateway (blocked by Q3) | M3 |
| 43 | ORD-01 | Back-office order list and detail | M4 Fulfil and learn |
| 44 | ORD-02 | Order and line status workflow | M4 |
| 45 | ORD-03 | My orders | M4 |
| 46 | LRN-05 | Course purchase and enrollment | M4 |
| 47 | LRN-07a | Manual enrollment (the access path for tenants without Commerce) | M4 |
| 48 | ADM-04 | Order confirmation and access email | M4 |
| 49 | LRN-06 | My courses and course player | M4 |
| 50 | ASM-08 | Attempts and auto-grading | M4 |
| 51 | PLT-12 | Tenant templates and demo data packs | M4 |

### Milestone demos

- **M1 Multi-tenant foundation**: the operator signs in with MFA to the console on the central domain (tenant staff cannot), creates tenant A (Commerce, CMS, Learning, Assessment) and tenant B (Learning, Assessment), and each tenant admin accepts the invitation and signs in to their own back office. Each back office shows only its entitled modules, and neither tenant can reach the other's data, which lives in its own tenant database. Submitting the same provisioning request twice creates one tenant and one database, a deploy with a new migration updates every tenant database and the console shows each tenant's schema version, and a reserved subdomain such as `admin` is refused. The house tenant exists on its internal plan, and our staff sign in to it through the normal back office. Each tenant's infrastructure profile shows its plan defaults, and the operator overrides one limit for tenant A. A run of failing test jobs in tenant A opens A's circuit breaker while tenant B's jobs keep completing on time, and the operator closes the breaker from the console. In staging this background work runs on NATS JetStream: stopping one NATS node interrupts nothing, and a critical job dispatched while the queue backend is unreachable runs once it is back, without loss or duplicate effect. A logo upload that would take a tenant over its storage quota is refused. Cross-tenant isolation tests run in the quality gate from here on.
- **M2 Catalogue, stock and content**: tenant A has products, stock, pages, menus and a course with a quiz. Tenant B has a course with a quiz, and no Commerce or CMS screens. The house tenant has the first marketing pages and an onboarding course, built with the same CMS and Learning features.
- **M3 Buy**: a customer of tenant A places and pays a mixed order.
- **M4 Fulfil and learn**: the eight MVP staging runs in `feature-catalog.md` pass (mixed order end to end, manual enrollment in tenant B, isolation, the operator creates a third tenant and changes its plan, the house tenant is isolated like any other, a deploy migrates every tenant database with failures isolated, and runtime isolation: one tenant's job failures and storage quota never affect another tenant, and queue-backend resilience: losing a NATS node or the whole backend for a few minutes loses no critical job).

Items with no dependency on each other can run in parallel: for example COR-25, PLT-05 and PLT-03 alongside COR-06; COR-36 alongside COR-28 (both need only COR-01 and COR-27); COR-29 alongside ADM-01 and COR-25 once COR-28 and COR-36 (or COR-36a, if split) are done; COR-30 alongside PLT-02 and PLT-05; the content features (24–31) alongside the stock features (22–23); and ORD-03 alongside LRN-05 and LRN-07a. The only item removed from the earlier single-tenant list is PLT-01 (tenant feature switches), which moved to R2 because COR-04 now does its MVP job.

## After the MVP

The order of the later waves is in `feature-catalog.md`: R2, then R3, then **SS (self-service signup, SIGN-01–SIGN-12)** as the last planned wave, which starts only when the "platform is stable" criteria (Q42) hold (D22). Nothing in SS is pulled forward; its extension points are already inside COR-02, COR-04 and COR-05 (MVP) and COR-10 (R2). Because every signup gets its own database (D23), SS planning also needs an answer to Q46 (cost guard for tiny tenants).

D24 adds to the later waves: COR-31 (failed jobs per tenant) and COR-32 (queue and worker monitoring) in R2 theme 1, right after COR-26; COR-33 (dedicated worker lane) and COR-34 (dedicated storage bucket) in R3, pulled into R2 only for a signed client that needs them (Q49); and COR-35 (client-owned bucket) in Later, only if Q48 says yes. The tenant's self-view of its usage against quotas is part of COR-09 (R2).

D25 changes two of those later items without moving them: COR-31 no longer waits on the Laravel Cloud failed-jobs dashboard, because failed jobs land in our own table on every host, and COR-32 reads queue depth, exactly per tenant, from COR-36's driver.
