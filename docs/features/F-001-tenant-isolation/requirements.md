---
feature: F-001-tenant-isolation
title: Tenant model and data isolation
stage: requirements
status: approved         # draft | approved
owner: business-analyst
updated: 2026-12-03
---

# F-001 Tenant model and data isolation — Requirements

Catalogue item **COR-01** (Must, MVP, milestone M1, first item in the delivery order). Constraints: ADR-0004 (tenancy, accepted; its data-placement parts, meaning the shared pool, row-level security and a tenant column on every row, are superseded by ADR-0008), ADR-0005 (modules, accepted), ADR-0006 (deployment, accepted), ADR-0007 (control plane and house tenant, accepted), **ADR-0008 (central database and one database per tenant, accepted)**. Identity rules: D17 / Q33 (accepted as proposed on 2026-12-03).

**Database layout (product-owner decision, 2026-12-03, Q-10).** One **central database** plus one **tenant database** per tenant, from day one.
- The central database holds the control plane: the tenant registry, domains, plans, entitlements, operators, and staff identities with their memberships.
- Each tenant database holds all of that tenant's data, including its customer and learner accounts. Tenant databases have no column that names the owning tenant: the database a record lives in is its owner.
- The application finds each tenant's database through the central registry.

These requirements describe the observable behaviour this layout must deliver. How the databases, connections and credentials are built is the architect's decision (ADR-0008).

## 1. Context & goals

- **Problem to solve.**
  - Corevia runs many client companies (tenants) on one deployment, each with its own database. One tenant must never see, reach, change or infer another tenant's data. Vision principle 3 makes isolation a product feature.
  - Separate databases remove most row-level mistakes, but they add new ways to fail: work that runs against the wrong database, against the central database, or against a default database when the tenant's own cannot be found. Shared infrastructure (cache, files, queues, broadcasts, search, logs) is still shared across tenants.
  - Most code is written by AI agents that copy the nearest pattern. Isolation therefore cannot depend on every developer remembering the tenant. It must hold by default, fail closed when something is forgotten, and be proven by automated tests in every later feature.
  - Every tenant database must have the same schema as the running release. With many tenant databases, a deploy that migrates only some of them, or stops at the first failure, would leave tenants broken or out of step.
  - Today the application is the single-tenant skeleton: one database, one `users` table, no tenant concept, and no isolation tooling. Every later feature (46 MVP items) is built and tested inside a tenant, so this feature comes first.
  - Our company is the data **processor** for tenants' customer data (Q13). Isolation is the technical control behind the processing agreement and behind the promise that operators cannot browse tenant data (ADR-0007 §4).
- **Business goals and success metrics.**
  - **The isolation test suite passes with every test tenant in its own database**, in both directions for every pair it tests (leading, US-19, US-23).
  - **Zero cross-tenant data exposure incidents in production** (lagging). It is also an entry criterion for self-service signup: "no isolation incident in the last six months" (Q42).
  - **Zero units of work served from a database other than their tenant's own** (lagging, from US-22 logs and incident reports).
  - **100 % of migrations** are classified as tenant or central and pass the schema guard, and **100 % of tenant-owned tables** are covered by at least one cross-tenant test, on every merge to the main branch from F-001 on (leading, measured by the quality gate).
  - **100 % of job types** are classified as tenant-scoped or platform-level on every merge (leading, measured by the quality gate).
  - **Every deploy brings 100 % of tenant databases to the release schema, or names each tenant that failed** (leading, US-24 rollout report).
  - **Adding isolation proof to a new resource takes one helper call** in its feature test, plus the fixture that creates the record (leading, checked in review of the first three features after F-001).
  - **Isolation overhead stays within the budget** in §7, measured by the ADR-0006 load test before the first paying tenant (leading).
- **Split (decided by the product owner at G1, 2026-12-03).** F-001 is delivered in two halves:
  - **F-001a** (US-1 to US-7, US-14 to US-21, US-23 and US-24): the tenant model, the tenant databases and their resolution, background work, creating tenant databases for tests and seeds, the schema rollout, and the test tooling. US-24 belongs here because the second feature that adds a tenant migration already needs it.
  - **F-001b** (US-8 to US-13 and US-22): cache, files, broadcasts, search, logs and traces, which are shared infrastructure that separate databases do not protect.
  - Both halves are Must for M1, except the Should stories.

## 2. Scope

**In scope**
- The **tenant** as a concept: a registry entry in the central database, with its own tenant database.
- The **tenant context**: every unit of work (request, job, queued listener, workflow step, per-tenant scheduled run, console command) runs for exactly one tenant, or for none. The tenant context decides which tenant database the work uses.
- **Fail closed**: with no tenant context, or with a tenant whose database cannot be resolved or reached, no tenant data is read or written, and the work never falls back to another tenant's database or to the central database.
- Isolation guarantees on every channel:
  - tenant databases, with a second barrier below the application query layer (US-4): the database access used for one tenant's work cannot reach another tenant's database;
  - the central database, which tenant-scoped feature code reaches only through platform contracts;
  - requests and route-model lookups (another tenant's record answers `404`);
  - queued jobs, queued listeners, workflows, scheduled tasks and console commands;
  - **shared infrastructure, which separate databases do not protect**: cache entries, rate-limit counters and locks, stored files, queues and their payloads, broadcasts and channel authorisation, search, and logs and traces. Each still carries the tenant identity in its keys or payloads (US-6, US-8 to US-13).
- Isolation under **concurrency and connection pooling**, with many tenant databases.
- The **tenant vs central** distinction: tenant migrations and central migrations kept apart, a list of central tables with a reason for each, and an allow-list of platform-level job types, each with a reason.
- Isolation that holds whatever the tenant's **status**, including suspended and deleted tenants.
- The **house tenant** isolated exactly like every other tenant, in its own tenant database (ADR-0007 §2).
- The **identity rules of D17**, only as far as they affect isolation: end-user accounts in each tenant's database, platform-level staff identities in the central database that reach a tenant only through a membership, operators without memberships. See Q-1.
- **Cross-tenant test tooling** that every later feature uses: the cross-tenant helper, the schema guard, the job registry guard, the central-access check, the coverage gate, and a self-check that the test setup really separates tenant databases.
- A **minimal way to create tenants, with their databases, for tests and local seeding**. It is not a production provisioning path.
- **Schema rollout**: bringing every tenant database to the release's schema on deploy, tenant by tenant, with the schema version of each tenant visible to operators (US-24, proposed in scope, Q-11).

**Out of scope**
- Resolving the tenant from a host, a path or an API credential, reserved host names, and the neutral page for unknown tenants: **COR-02**. F-001 provides the tenant context that COR-02 fills; its ACs establish the tenant directly in tests.
- The operator console, operator sign-in, MFA and the platform audit: **COR-03**. F-001 makes the schema version of each tenant available through a console command (AC-24.3); a screen for it belongs to COR-03.
- Plans, module entitlements and the `RequireModule` check: **COR-04**.
- Production tenant creation, the single idempotent `ProvisionTenant` entry point and reserved slugs: **COR-05**. In production, creating a tenant creates its database and brings it to the current schema; COR-05 delivers that. F-001 only provides the means to create tenant databases for tests and local seeds (US-21).
- The shared Contact record: **COR-06**.
- Lifecycle transitions (trial, suspension, cancellation, purge) and what each status means for each surface (for example a read-only back office when suspended): **COR-08**, `state-machines.md` §1. F-001 only guarantees that isolation does not depend on the status.
- Operator roles and impersonation: **COR-12** and **COR-13**.
- Aggregated platform metrics, the operator's only other cross-tenant read path: **COR-26**.
- Per-tenant rate limits and fair use (noisy neighbours): **COR-14**. F-001 only guarantees that rate-limit counters are kept per tenant.
- **Per-tenant backup, restore, export and deletion.** As a consequence of this layout they become operations on the tenant's database (plus its files and shared-infrastructure entries), owned by **COR-15** and **COR-16** (BR-18). F-001 delivers none of them.
- Placing a tenant database on a particular server or region (data residency, Q31) and moving a tenant database between servers: the former **COR-23** (R3+), whose catalogue wording assumes a shared pool and needs revision (Q-15).
- House tenant setup, its internal plan and the "at most one house tenant" rule: **COR-25**.
- Sign-in, invitation and registration flows for staff and end users: **ADM-01**, **CUS-01**.
- Choosing an external search engine. F-001 proves search isolation on the configured database search engine (Q-6).

## 3. Actors

| Actor | Description | Permissions |
|---|---|---|
| Platform (system) | The application itself: request handling, workers, scheduler, real-time server | Runs every unit of work for exactly one tenant, or for none. At runtime, tenant work uses only its own tenant's database and reaches central data only through platform contracts. |
| Platform developer | A human developer or an AI agent who builds features on the platform | Uses the tenant context, the test helpers and the guards. Cannot merge a migration, table or job type that the guards reject. |
| Code reviewer / QA engineer | Reviews diffs (stage 3b) and verifies features (stage 4) | Relies on the quality gate results as evidence of isolation |
| Platform operator | Our company's staff in the control plane | Central data only. Runs the schema rollout and reads its report. No tenant membership and no tenant data access in F-001 (impersonation is COR-13). |
| Tenant (data controller) | A client company, represented by its tenant admin | Owns its data and its tenant database. Expects that no other tenant and no operator can reach it. |
| Tenant staff | A platform-level staff identity (central database) with memberships in one or more tenants (D17) | Reaches a tenant's data only through an active membership in that tenant |
| End user | A customer or learner, with an account stored in one tenant's database (D17) | Reaches only their own tenant's data, within that tenant's rules |

## 4. User stories

| ID | As a… | I want… | So that… | Priority (MoSCoW) |
|---|---|---|---|---|
| US-1 | tenant admin | every record of my business to stay in my tenant's database for its whole life | no other tenant can ever claim or receive it | Must |
| US-2 | platform developer | code that runs without a tenant to read no tenant data and to store nothing | a forgotten tenant context fails safe instead of leaking or mixing data | Must |
| US-3 | tenant admin | another tenant's records to be unreachable through any request, even by guessing IDs | my staff and customers can only work with my data, and cannot learn that other records exist | Must |
| US-4 | tenant admin | work without a resolved tenant to fail, and the database access used for one tenant's work to be unable to reach another tenant's database | one coding mistake cannot run work against the wrong database or expose my data | Must |
| US-5 | tenant admin | business values that must be unique (a slug, an email) to be unique within my tenant | I can use any name or email without colliding with, or learning about, other tenants | Must |
| US-6 | platform developer | jobs, queued listeners and workflows to run in the tenant they were started for | background work never reads or writes another tenant's data | Must |
| US-7 | platform operator | per-tenant scheduled work and console commands to run tenant by tenant | maintenance for one tenant never touches another, and one tenant's failure does not stop the others | Must |
| US-8 | tenant admin | cached data, rate-limit counters and locks to be kept per tenant | another tenant can neither read my cached data nor use up my limits | Must |
| US-9 | tenant admin | my stored files to be reachable only within my tenant | my documents, images and course files never appear for another tenant | Must |
| US-10 | end user or tenant staff | real-time updates for a tenant to reach only people who belong to that tenant | live order or attempt updates never reach another tenant's users | Must |
| US-11 | end user or tenant staff | search to return only my tenant's records | search never reveals another tenant's products, courses or contacts | Must |
| US-12 | platform operator | every log line written for a tenant to name that tenant | incidents and processing records can be traced and extracted per tenant | Must |
| US-13 | platform operator | every trace written for a tenant to name that tenant | performance problems can be traced to one tenant | Should |
| US-14 | tenant admin | isolation to hold under heavy concurrent load and reused (pooled) database connections | busy periods on other tenants cannot leak their context or their database into my requests | Must |
| US-15 | tenant admin | my data to stay isolated whatever my tenant's status | a suspended, cancelled or deleted tenant is never a gap in isolation | Must |
| US-16 | platform operator | the house tenant to be isolated exactly like every client tenant | our own business data is protected the same way, and the platform has no special back door | Must |
| US-17 | tenant admin | accounts and staff access to follow the platform identity rules (D17) | my customers are my own, and staff reach my tenant only when I gave them a membership | Must |
| US-18 | code reviewer | the quality gate to keep tenant migrations and central migrations apart, and to reject a table that sits in the wrong kind of database | no tenant data lands in the central database, and no control-plane data lands in a tenant database | Must |
| US-19 | platform developer | one helper that proves a resource is isolated across two tenant databases | every feature can prove isolation with almost no extra test code | Must |
| US-20 | QA engineer | the quality gate to fail when a tenant-owned table has no cross-tenant test | "every feature includes a cross-tenant test" is enforced, not just written down | Must |
| US-21 | platform developer | a minimal way to create tenants, each with its own database at the current schema, in tests and local seeds | I can write isolation tests before production provisioning (COR-05) exists | Must |
| US-22 | platform operator | attempts to use tenant data without a tenant, or to reach another database, to be logged | silent fail-closed results do not hide bugs | Should |
| US-23 | tenant admin | my tenant's data to live in its own database, and work for my tenant to stop rather than use any other database when mine cannot be resolved or reached | no misconfiguration or outage can put my data in, or serve it from, the wrong place | Must |
| US-24 | platform operator | every tenant database brought to the release's schema on deploy, tenant by tenant, with each tenant's schema version visible | one failing tenant does not block the others, and I know exactly which tenants are behind | Must *(Q-11: confirmed)* |

## 5. Acceptance criteria

Each criterion must be verifiable by a feature test or a direct component test (AGENTS.md). Terms used below:
- "A request in tenant B's context" means, until COR-02 exists, a request to a test-only, tenant-scoped route for which the test establishes tenant B directly.
- "A tenant-owned table" is a table created by tenant migrations, so it exists in every tenant database. "Record R of tenant A" is a record in a tenant-owned table of tenant A's database. F-001 may use a test-only fixture table, which the architect chooses.
- "A raw database statement" means a statement that bypasses the application's tenant-aware data access but runs with the database access the application uses for the current unit of work.
- "Refused for lack of a tenant" means the operation fails with an error that says no tenant is established, and no row is read or written in any tenant database or in the central database.
- "A neutral error" means a response that is identical for every tenant and names no database, host, tenant identifier or internal detail (status: Q-13).
- Every AC runs with tenants A and B in two separate tenant databases, with the per-tenant database access of AC-4.4 in force (self-check: AC-4.6).

Criteria marked **Withdrawn (database per tenant, ADR-0008)** keep their IDs and are not tested.

### US-1 Every tenant-owned record belongs to exactly one tenant
- **AC-1.1** — Given a unit of work in tenant A's context, When code creates a tenant-owned record, Then the record is stored in tenant A's database and in no other database.
- **AC-1.2** — Withdrawn (database per tenant, ADR-0008). Records no longer state an owning tenant that code could set to tenant B. Writing into another tenant's database is covered by AC-4.2 and AC-4.4.
- **AC-1.3** — Withdrawn (database per tenant, ADR-0008). A record has no owning-tenant value that could be changed. Moving data between tenants stays forbidden (BR-2).
- **AC-1.4** — Given a unit of work in tenant A's context, When code asks for the current tenant, Then it gets tenant A.
- **AC-1.5** — Given a unit of work with no tenant context, When code asks for the current tenant, Then it gets an explicit "no tenant" answer that equals no existing tenant, including the house tenant.
- **AC-1.6** — Given a unit of work in tenant A's context, When code tries to enter tenant B's context inside it, Then the attempt fails with an error and no tenant B data is read or written. *(assumption: one unit of work never switches tenants; cross-tenant work is a fan-out of separate units, BR-7)*

### US-2 Fail closed without a tenant context
- **AC-2.1** — Given records of tenants A and B exist, When code with no tenant context reads a tenant-owned table, Then the read is refused for lack of a tenant and returns no rows.
- **AC-2.2** — Given no tenant context, When code writes a new record to a tenant-owned table, Then the write is refused for lack of a tenant and nothing is stored in any database.
- **AC-2.3** — Given record R of tenant A and no tenant context, When code updates or deletes R by its ID, Then the operation is refused for lack of a tenant and R is unchanged.
- **AC-2.4** — Given a route declared tenant-scoped, When a request reaches it and no tenant has been established for the request, Then the response is `404` and no tenant-owned data is read.
- **AC-2.5** — Given no tenant context, When platform-level code reads central data through a platform contract (for example the tenant registry), Then it gets the data normally.

### US-3 Requests and route-model lookups
- **AC-3.1** — Given record R of tenant A, When a request in tenant B's context asks to show R by its ID, Then the response is `404`.
- **AC-3.2** — Given record R of tenant A, When a request in tenant B's context asks to update R by its ID, Then the response is `404` and R is unchanged.
- **AC-3.3** — Given record R of tenant A, When a request in tenant B's context asks to delete R by its ID, Then the response is `404` and R still exists.
- **AC-3.4** — Given records of tenants A and B, When a request in tenant B's context lists the resource, Then the response contains only tenant B's records and its total count equals tenant B's record count.
- **AC-3.5** — Given record R of tenant A and an ID that exists in no tenant, When a request in tenant B's context asks for each, Then both responses have the same status (`404`) and the same body.
- **AC-3.6** — Given record R of tenant A, When a request in tenant B's context submits R's ID as a reference in its input (for example as the parent of a new record), Then the request fails validation as "not found" (`422`) and nothing is stored.
- **AC-3.7** — Given a tenant-scoped request in tenant A's context that writes a record and then ends with a server error (status `500` or higher), When the response has been sent, Then the record is not stored in tenant A's database.

### US-4 Defence in depth: no tenant, no database; one tenant's access cannot reach another's database
These are requirements on the outcome. The architect decides the mechanism (ADR-0008).
- **AC-4.1** — Given records of tenant A, When code in tenant B's context reads the tenant-owned table with any query, including a raw database statement with no tenant filter, Then it gets zero of tenant A's rows.
- **AC-4.2** — Given a unit of work in tenant B's context, When code writes a row through a raw database statement, Then the row is stored only in tenant B's database and tenant A's database is unchanged.
- **AC-4.3** — Given record R of tenant A, When code in tenant B's context updates or deletes a record with R's ID through a raw database statement, Then none of tenant A's rows is affected and R is unchanged.
- **AC-4.4** — Given the database access the running application (web, workers, scheduler) uses for tenant A's work, When it is used to read from or write to tenant B's database, Then the database refuses, and no tenant B row is read or written. Only deploy-time migrations (US-24) and tenant database creation (US-21, COR-05) use access that reaches more than one tenant database.
- **AC-4.5** — Withdrawn (database per tenant, ADR-0008). It checked for a tenant setting left on a shared connection, which belonged to the row-level-security design. Leaks between units of work are covered by AC-14.2 and AC-14.3.
- **AC-4.6** — Given a test environment in which two test tenants resolve to the same database, or the database access for one tenant's work can read another tenant's database or the central database's tables, When the test suite runs, Then a self-check fails the suite instead of letting isolation tests pass unenforced.
- **AC-4.7** — Given no tenant context, When code runs a raw database statement against a tenant-owned table name, Then it fails, and no row is returned from any tenant database or from the central database.
- **AC-4.8** — Given the database access used for tenant A's work, When it is used to read the central database's tables, Then the database refuses. *(assumption, Q-14: central data reaches tenant work only through platform contracts, which run with the platform's own access)*

### US-5 Uniqueness per tenant
- **AC-5.1** — Given tenant A has a record with the unique business value "summer-sale", When tenant B creates a record with "summer-sale", Then the record is stored.
- **AC-5.2** — Given tenant A has a record with "summer-sale", When tenant A creates a second record with "summer-sale", Then the creation is refused with a validation error on that field (`422` over HTTP) and nothing is stored.
- **AC-5.3** — Given two concurrent requests in tenant A's context that each create a record with "summer-sale", When both complete, Then exactly one record is stored and the other request gets the validation error.
- **AC-5.4** — Withdrawn (database per tenant, ADR-0008). Tenant B's uniqueness check runs only in tenant B's database, so it cannot see or reveal tenant A's values. AC-5.1 already proves independence.

### US-6 Jobs, queued listeners, workflows and background work
- **AC-6.1** — Given a tenant-scoped job dispatched in tenant A's context, When a worker runs it, Then it reads and writes only tenant A's database and sees zero of tenant B's rows.
- **AC-6.2** — Given no tenant context, When code dispatches a tenant-scoped job without naming a tenant, Then the dispatch fails with an error and no job is queued.
- **AC-6.3** — Given a tenant-scoped job that reaches a worker without a tenant, When the worker handles it, Then the job's work does not run, the job ends as failed with a reason that names the missing tenant, and no tenant data is read or written.
- **AC-6.4** — Given an event raised in tenant A's context, When a queued listener handles it, Then the listener sees only tenant A's data.
- **AC-6.5** — Given a workflow started for tenant A, When each of its steps runs, including a step that runs after the workflow resumes from a wait, Then each step sees only tenant A's data.
- **AC-6.6** — Given a job type that is neither tenant-scoped nor on the platform-job allow-list, When the quality gate runs, Then it fails and names the job type.
- **AC-6.7** — Given a request in tenant A's context that starts work outside its own unit of work (background work, a goroutine, or work outside the request transaction) without re-entering tenant A, When that work reads tenant-owned data, Then the read is refused for lack of a tenant.

### US-7 Scheduled tasks and console commands
- **AC-7.1** — Given eligible tenants A and B (BR-11) and a per-tenant scheduled task, When the task runs once, Then exactly one unit of work runs for A and exactly one for B, each in its own tenant's context.
- **AC-7.2** — Given a per-tenant scheduled task whose unit of work for tenant A fails (including because tenant A's database is unreachable), When the task runs, Then the unit of work for tenant B still completes.
- **AC-7.3** — Given tenant C is suspended, When a per-tenant scheduled task runs, Then no unit of work runs for tenant C, unless the task declares that it also runs for suspended tenants.
- **AC-7.4** — Given a platform-level scheduled task (no tenant context), When it reads a tenant-owned table, Then the read is refused for lack of a tenant.
- **AC-7.5** — Given a console command that works on tenant data, When it is run without naming a tenant, Then it exits with a non-zero status and an error message, and no data changes.
- **AC-7.6** — Given a console command that works on tenant data, When it is run naming tenant A, Then it reads and changes only tenant A's data.

### US-8 Cache, rate limits and locks
Shared infrastructure: separate databases do not protect it, so the tenant identity must be part of every key (BR-8).
- **AC-8.1** — Given tenant A has cached a value under the key "menu", When code in tenant B's context reads "menu", Then it gets a cache miss.
- **AC-8.2** — Given tenants A and B each cached a different value under "menu", When each reads "menu" in its own context, Then each gets its own value.
- **AC-8.3** — Given tenant A has cached "menu", When code in tenant B's context forgets "menu", Then tenant A's value is still cached.
- **AC-8.4** — Given tenant A has used up the limit of the named rate limiter "login", When code in tenant B's context hits "login", Then tenant B is allowed.
- **AC-8.5** — Given tenant A holds the lock named "reindex", When code in tenant B's context acquires "reindex", Then tenant B gets the lock.

### US-9 Stored files
Shared infrastructure: the tenant identity must be part of every storage path (BR-8).
- **AC-9.1** — Given tenant A stored a file at the logical path "logo.png", When code in tenant B's context reads "logo.png", Then the file is not found.
- **AC-9.2** — Given tenant A stored a file, When the storage is inspected, Then the file is under tenant A's own location (`tenants/{A}/…`, ADR-0004 checklist).
- **AC-9.3** — Given tenants A and B each stored files, When code in tenant B's context lists its files, Then the list contains only tenant B's files.
- **AC-9.4** — Given a unit of work in tenant B's context, When code reads or writes a logical path that resolves outside tenant B's location (for example "../{A}/logo.png"), Then the operation is refused and no file is read or written.

### US-10 Broadcasts and channels
Shared infrastructure: the tenant identity must be part of every channel name (BR-8).
- **AC-10.1** — Given an event broadcast from tenant A's context, When the broadcast is sent, Then it goes only to channels whose name belongs to tenant A.
- **AC-10.2** — Given a signed-in user with no active membership and no end-user account in tenant A, When the user asks to join one of tenant A's private channels, Then authorisation is denied.
- **AC-10.3** — Given a staff user with an active membership in tenant A, When the user asks to join one of tenant A's private channels, Then authorisation is granted (feature-level rules can still narrow it).

### US-11 Search
Shared infrastructure when an engine outside the tenant database is used: the tenant identity must be part of every search filter (BR-8, Q-6).
- **AC-11.1** — Given tenants A and B both have searchable records that match the term "yoga", When a search for "yoga" runs in tenant B's context, Then the results contain only tenant B's records.
- **AC-11.2** — Given searchable records of tenants A and B, When a search runs with no tenant context, Then it returns no results.

### US-12 Logs
- **AC-12.1** — Given a unit of work in tenant A's context, When code writes a log line, Then the line has a tenant field equal to tenant A's identifier.
- **AC-12.2** — Given a job dispatched in tenant A's context, When the job writes a log line on a worker, Then the line has a tenant field equal to tenant A's identifier.
- **AC-12.3** — Given a unit of work with no tenant context, When code writes a log line, Then the line names no tenant.

### US-13 Traces
- **AC-13.1** — Given a unit of work in tenant A's context, When a trace span is recorded, Then the span carries a tenant attribute equal to tenant A's identifier.

### US-14 Concurrency and connection pooling
- **AC-14.1** — Given 1,000 units of work interleaved across tenants A, B and C, with each tenant database's connection pool limited to one connection, When they all run, Then every unit sees only its own tenant's rows and zero cross-tenant reads occur.
- **AC-14.2** — Given a unit of work for tenant A has finished in an application process, When the next unit of work with no tenant context runs in the same process, Then its reads of tenant-owned data are refused for lack of a tenant and it reaches neither tenant A's database nor any other.
- **AC-14.3** — Given a unit of work for tenant A fails and rolls back in an application process, When the next unit of work for tenant B runs in the same process, Then it uses tenant B's database and sees only tenant B's rows.

### US-15 Isolation whatever the tenant's status
- **AC-15.1** — Given tenant A is suspended, When code in tenant B's context reads the tenant-owned table, Then it gets zero of tenant A's rows.
- **AC-15.2** — Given tenant A is cancelled, When code in tenant B's context reads the tenant-owned table, Then it gets zero of tenant A's rows.
- **AC-15.3** — Given tenant A is purged (the registry keeps only its tombstone) while its tenant database still exists, When a unit of work tries to enter tenant A's context, Then entering fails closed as in AC-23.3, and code in tenant B's context sees zero of tenant A's rows.
- **AC-15.4** — Given tenant A has tenant-owned records, When tenant A's status changes (for example from active to suspended), Then none of tenant A's records is changed, moved or deleted.

### US-16 The house tenant is isolated like every tenant
- **AC-16.1** — Given the house tenant H and a client tenant A, each with its own tenant database, When the cross-tenant helper runs with H as the owner and A as the other tenant, and then the other way round, Then both runs pass.
- **AC-16.2** — Given records of the house tenant, When code with no tenant context reads the tenant-owned table, Then the read is refused for lack of a tenant (the house tenant is not "tenant zero" and its database is not a default).
- **AC-16.3** — Given code under `modules/` that refers to the house-tenant flag, When the quality gate runs, Then it fails and names the file (ADR-0007 §2).

### US-17 Identity rules (D17)
End-user accounts live in their tenant's database. Staff identities, operators and memberships live in the central database.
- **AC-17.1** — Given an end-user account with the email "lan@example.com" in tenant A, When an end-user account with the same email is created in tenant B, Then both accounts exist as two distinct accounts.
- **AC-17.2** — Given an end-user account with the email "lan@example.com" in tenant A, When a second end-user account with the same email is created in tenant A, Then the creation is refused and only one account exists.
- **AC-17.3** — Given end-user accounts with the email "lan@example.com" in tenants A and B, When code in tenant A's context looks up the end user by that email, Then it gets tenant A's account only.
- **AC-17.4** — Given an end user of tenant A, When that user acts in tenant B's context, Then the user is treated as unknown (`404`) and no tenant B data is read.
- **AC-17.5** — Given a staff identity with an active membership in tenant A only, When it acts in tenant B's context, Then it is refused with `404` and no tenant B data is read.
- **AC-17.6** — Given a staff identity with active memberships in tenants A and B, When it acts in tenant A's context and then in tenant B's context, Then each unit of work sees only that tenant's data.
- **AC-17.7** — Given a staff identity whose membership in tenant A is invited but not accepted, or deactivated, When it acts in tenant A's context, Then it is refused with `404`, exactly as without a membership.
- **AC-17.8** — Given a staff identity with the email "minh@example.com", When a second staff identity with the same email is created, Then the creation is refused.
- **AC-17.9** — Given a staff identity and an end-user account of tenant A that share the email "minh@example.com", When a lookup for staff by that email runs, and then a lookup for tenant A's end users by that email, Then each returns only its own identity, and neither identity is accepted in place of the other.
- **AC-17.10** — Given an operator identity, When it acts in any tenant's context, Then it is refused with `404` and no tenant data is read (impersonation is COR-13).

### US-18 Tenant and central schemas kept apart (schema guard)
- **AC-18.1** — Given a new migration that is declared neither as a tenant migration nor as a central migration, When the quality gate runs, Then it fails and names the migration.
- **AC-18.2** — Withdrawn (database per tenant, ADR-0008). It checked row-level security on tenant-owned tables.
- **AC-18.3** — Withdrawn (database per tenant, ADR-0008). It checked that unique rules included the tenant. In a tenant database every unique rule is already per tenant.
- **AC-18.4** — Withdrawn (database per tenant, ADR-0008). It checked for an index that starts with the tenant.
- **AC-18.5** — Given a table created by central migrations that has no written reason in the central-table list, When the quality gate runs, Then it fails and names the table; an entry with a reason passes.
- **AC-18.6** — Given a migration declared as both a tenant and a central migration, or a tenant migration that changes the central database, or a central migration that changes a tenant database, When the quality gate runs, Then it fails and names the migration.
- **AC-18.7** — Given all migrations applied to a test central database and a test tenant database, When the quality gate compares them, Then it fails if a table created by tenant migrations exists in the central database, or a table created by central migrations exists in the tenant database, and names the table and the database.

### US-19 Cross-tenant test helper
- **AC-19.1** — Given a correctly isolated tenant-owned resource and tenants A and B with separate tenant databases, When a feature test calls the cross-tenant helper for it, Then the helper passes after asserting all of these: show, update and delete of tenant A's record from tenant B's context answer `404`; the list in tenant B's context does not contain it; a raw read in tenant B's context sees zero of tenant A's rows; and a raw write in tenant B's context leaves tenant A's database unchanged (AC-4.2).
- **AC-19.2** — Given a resource whose show action loads the record without going through the current tenant's database (for example from a fixed database), When the helper runs, Then it fails with a message that names the action that leaked.
- **AC-19.3** — Given a test setup in which tenant B's context resolves to tenant A's database, When the helper runs, Then it fails with a message that names both tenants.
- **AC-19.4** — Given a tenant-owned table with no HTTP resource (for example one written only by jobs), When the helper runs in its database-only form, Then it asserts the raw read and raw write checks of AC-19.1 and passes or fails on those alone.

### US-20 Coverage gate (definition of done for every later feature)
- **AC-20.1** — Given a tenant-owned table that no cross-tenant helper call covers, When the quality gate runs, Then it fails and names the table.
- **AC-20.2** — Given every tenant-owned table is covered by at least one cross-tenant helper call, When the quality gate runs, Then the coverage check passes.
- **AC-20.3** — Given a developer runs the standard quality gate (`scripts/verify.sh`) or CI runs on a pull request, When the run finishes, Then the schema guard (US-18), the job registry guard (AC-6.6), the house-flag check (AC-16.3), the central-access check (AC-23.7), the test-setup self-check (AC-4.6) and the coverage gate have all run as part of it.

### US-21 Tenants, with their databases, for tests and local seeding
- **AC-21.1** — Given a feature test, When the developer creates a tenant with one call and no arguments, Then a tenant exists in the registry with status `active`, a unique identifier and a unique short name.
- **AC-21.2** — Given a feature test, When the developer creates two tenants, Then they have different identifiers and different short names.
- **AC-21.3** — Given a feature test, When the developer creates a tenant marked as the house tenant, Then the registry shows it as the house tenant.
- **AC-21.4** — Given the application runs in the production environment, When the test-and-seed tenant creation is invoked, Then it fails with an error, and no tenant and no database is created.
- **AC-21.5** — Given any tenant created by this path, When its identifier is compared with the "no tenant" value, Then they differ.
- **AC-21.6** — Given a feature test, When the developer creates a tenant, Then the tenant has its own tenant database at the current tenant schema version, and a read of a tenant-owned table in its context returns zero rows.
- **AC-21.7** — Given a feature test, When the developer creates two tenants, Then their registry entries point to two different tenant databases.
- **AC-21.8** — Given a fresh local environment, When the local seed runs, Then each demo tenant has its own tenant database at the current schema; When the seed runs a second time, Then no duplicate tenant or tenant database is created.

### US-22 Visibility of fail-closed events
- **AC-22.1** — Given no tenant context, When code queries tenant-owned data through the application's tenant-aware data access, Then a warning log entry is written that says the tenant context is missing and names the data type, and the query is refused for lack of a tenant.
- **AC-22.2** — Given a unit of work in tenant B's context, When an attempt to reach another tenant's database or the central database's tables is refused (AC-4.4, AC-4.8, AC-23.8), or tenant B's database cannot be resolved or reached (AC-23.3, AC-23.5), Then an error log entry is written that names tenant B and the kind of failure, and contains no row values and no credentials.

### US-23 Every tenant has its own database, and fails closed without it
- **AC-23.1** — Given tenants A and B, each with its own tenant database, When a unit of work runs in each tenant's context, Then each reads and writes only its own tenant database and sees only its own rows.
- **AC-23.2** — Given tenants A and B as in AC-23.1, When the cross-tenant helper runs with A as the owner and B as the other tenant, and then the other way round, Then both runs pass.
- **AC-23.3** — Given a tenant whose registry entry has no database, When a unit of work tries to enter its context, Then entering fails with an error, a request gets a neutral error, and no tenant data is read or written. No default database, other tenant's database or central database is used in its place.
- **AC-23.4** — Withdrawn (database per tenant, ADR-0008). There is no choice of placement and therefore no default placement.
- **AC-23.5** — Given tenant A whose registry entry names a database that is unreachable, When a request arrives in tenant A's context, Then the response is a neutral error, no data is read from any other database, and a request in tenant B's context at the same time succeeds normally.
- **AC-23.6** — Given a tenant-scoped job for tenant A whose database is unreachable, When a worker handles it, Then the job's work does not run against any other database, the job is retried later or ends as failed with a reason that says tenant A's database is unavailable, and jobs for tenant B keep running.
- **AC-23.7** — Given code under `modules/` that addresses the central database directly instead of through a platform contract, When the quality gate runs, Then it fails and names the file.
- **AC-23.8** — Given a unit of work in tenant A's context, When code queries a central table (for example the tenant registry) through the tenant's database access, Then the query fails and no central data is returned.
- **AC-23.9** — Given a platform contract that reads control-plane data about the current tenant (for example its registry entry), When it is called in tenant A's context, Then it returns data about tenant A only, never about another tenant.

### US-24 Schema rollout across tenant databases *(Q-11: confirmed)*
- **AC-24.1** — Given tenants A (active) and C (suspended) whose databases are at tenant schema version n, and a release that adds tenant migration n+1, When the schema rollout runs, Then both tenant databases are at version n+1 and the central database is not changed by tenant migrations.
- **AC-24.2** — Given tenants A and B at version n and a migration n+1 that fails for tenant A, When the schema rollout runs, Then tenant B's database is at version n+1, tenant A's database is still at version n with no part of migration n+1 applied, and the rollout ends with a non-zero status and a report that names tenant A and the failed migration.
- **AC-24.3** — Given a finished rollout, When the operator lists tenant schema versions through the console command, Then every tenant appears with its identifier, its schema version and a status of current, behind or failed.
- **AC-24.4** — Given a rollout that left tenant A failed and tenant B current, When the rollout runs again after the fault is fixed, Then only tenant A is migrated and tenant B's database is unchanged; and when it runs once more, Then nothing changes and every tenant is reported current.
- **AC-24.5** — Given tenant A's database is behind the schema version the running release needs, When a request arrives in tenant A's context, Then the response is a neutral error and no tenant A data is written, while requests for current tenants succeed. *(Q-11: confirmed)*

## 6. Business rules & data

| ID | Rule |
|---|---|
| BR-1 | Every stored record is either **tenant data** (in its tenant's database) or **central data** (in the central database, in a table listed with a reason). There is no third kind. Shared infrastructure (cache, sessions, queues, workflows, feature flags, files, search, logs), wherever it is stored, is shared across tenants, so every key or payload that tenant code writes to it carries the tenant (BR-8). |
| BR-2 | A tenant's record is created in that tenant's database and stays there for its whole life. Moving data between tenants is not a feature of the platform. |
| BR-3 | **No tenant context means no tenant data**: reads and writes of tenant data are refused, and no tenant database is used. Work never falls back to another tenant's database, a default database or the central database. The "no tenant" value never designates a real tenant, including the house tenant, which is not literally tenant zero (ADR-0007 §2). |
| BR-4 | Another tenant's record is indistinguishable from a record that does not exist: `404`, never `403`, with the same body. No error message, validation message or log line shown to a tenant contains another tenant's identifiers or data. |
| BR-5 | Uniqueness of tenant business values (slugs, SKUs, emails of end users, codes) is enforced within the tenant's database. Values in different tenants are independent. Values that must be unique platform-wide are central data: for example the tenant short name, hosts, and the emails of staff identities and operators. |
| BR-6 | Isolation applies the same way whatever the tenant's status, plan or house flag. |
| BR-7 | Every unit of tenant work names exactly one tenant, explicitly, when it is started. The tenant is never guessed from ambient state when the work runs. Work across tenants is a fan-out of separate single-tenant units. |
| BR-8 | Shared infrastructure names written by tenant code include the tenant: cache keys, rate-limit keys, lock names, queued job and event payloads, file locations (`tenants/{id}/…`), channel names (`t.{tenant}.…`), search filters, feature-flag scopes, and log and trace fields (ADR-0004 checklist). Separate tenant databases do not remove this need. |
| BR-9 | At runtime, the database access used for one tenant's work cannot reach another tenant's database. Tenant-scoped feature code reaches central data only through platform contracts. Only deploy-time migrations (US-24) and tenant database creation (US-21, COR-05) use access that reaches more than one tenant database. Operators have no cross-tenant read path in F-001. The two paths that ADR-0007 §4 allows come with COR-26 (aggregated metrics) and COR-13 (impersonation), and both run inside one tenant's context. |
| BR-10 | **Identity (D17).** End-user accounts (customers, learners) live in their tenant's database, and an end-user email is unique within a tenant. Staff and operators are platform-level identities in the central database, and their email is unique per kind across the platform. Staff reach a tenant only through an **active** membership in it. Operators have no memberships. A staff identity and an end-user account with the same email are distinct identities and are never interchangeable. |
| BR-11 | Per-tenant scheduled work runs by default for tenants in `trial`, `active` and `past_due`. It skips `suspended` unless the task declares otherwise, and skips every other status (`state-machines.md` §1.1). *(assumption, aligned with the state machine; COR-08 may refine it)* |
| BR-12 | The test-and-seed tenant creation (US-21) works only outside production. It is not a provisioning path. In production, `ProvisionTenant` (COR-05) is the only way to create a tenant and its database (ADR-0007 §5.1). |
| BR-13 | **Database per tenant (ADR-0008).** Every tenant has its own tenant database, recorded in its registry entry in the central database. A tenant whose registry entry names no database, or whose database is unreachable, fails closed: its work gets a neutral error, and no other database is used in its place. *(Replaces the former "shared or dedicated database, per tenant, movable" rule.)* |
| BR-14 | Adding a table to the central database, or a job type to the platform-job allow-list, needs a written reason and the tech lead's approval in the feature's architecture document. |
| BR-15 | **Central database.** It holds the control plane: the tenant registry, domains, plans, entitlements, operators, and staff identities with memberships. It holds no tenant business data and no end-user accounts. |
| BR-16 | **Schema rollout.** On every deploy, every tenant database whose tenant is not purged is brought to the release's tenant schema, tenant by tenant. A failure for one tenant does not stop the others, and leaves that tenant at its previous version. Each tenant's schema version is recorded and visible to operators. Central migrations run once, against the central database only. *(US-24, assumption, Q-11)* |
| BR-17 | **Provisioning.** Creating a tenant creates its database and brings it to the current tenant schema before the tenant can be used. In production this is COR-05; for tests and local seeds it is US-21. |
| BR-18 | **Consequence for lifecycle operations.** Per-tenant backup, restore, export and deletion become operations on the tenant's database (plus its files and shared-infrastructure entries). They are owned by COR-15 and COR-16; F-001 delivers none of them. |

This feature has no money, stock, order or payment rules.

Data to store (conceptual, not a schema; `domain-model.md` §3 is the reference):
- **Tenant** (central registry entry): a stable identifier that is never the "no tenant" value, a display name, a unique short name, a lifecycle status from the full set in `state-machines.md` §1 (F-001 only needs to set the values its tests use), the house-tenant flag, a reference to the tenant's database, and the tenant schema version of that database with the result of its last rollout.
- **Owning tenant** of every tenant-owned record: implied by the tenant database the record lives in. Tenant databases have no column that names the owning tenant (ADR-0008).
- **Central-table list**: the tables of the central database, each with a reason.
- **Platform-job allow-list** of job types that run without a tenant, each with a reason.
- **Identity kind** of each identity (operator, staff, end user). Staff and operators in the central database; end-user accounts in their tenant's database (see Q-1).
- **Membership** between a staff identity and a tenant, in the central database, with a status (invited, active, deactivated) (see Q-1).

## 7. Non-functional requirements

- **Scale target (Q-12: confirmed).** The design must hold for **200 tenant databases per deployment**, of which up to **50 are active at the same time**. This is ten times the year-one estimate (under 20 tenants, Q20), so the layout is not revisited soon after launch.
- **Performance (budget, assumption, Q-3; Q-12 confirmed).**
  - Establishing the tenant context for a tenant whose database is already open in the process adds at most **2 ms at p95** of server time per request, job or workflow step, and at most **one extra database round trip** per unit of work.
  - The **first** unit of work for a tenant whose database is not yet open in the process adds at most **100 ms at p95** of server time (Q-12).
  - With isolation on, the p95 latency of the reference tenant-scoped route rises by at most **5 %** compared with the same route without isolation, at the Q20 baseline load (under 20 tenants, under 100 orders per tenant per day, under 500 simultaneous exam takers).
  - **Connection limits.** With 200 tenant databases and 50 active tenants, the total number of open database connections stays within the ADR-0006 connection budget, and isolation still holds (AC-14.1). Idle tenants must not each hold connections in a way that breaks that budget.
  - **Schema rollout.** For 200 tenant databases and a typical additive migration, the rollout finishes within **10 minutes** (Q-12).
  - **Test tenants.** Creating a test tenant with its database (US-21) takes at most **1 s at p95** on CI, so that the test suite stays usable (Q-12).
  - Measured by the ADR-0006 load test (action item 4) before the first paying tenant.
- **Concurrency and pooling.**
  - Isolation holds with any pool size, including a pool of one connection per tenant database (AC-14.1), and behind the production connection pooler, if one is used (ADR-0008).
  - No database connection or tenant setting carries one tenant's work into another unit of work (AC-14.2, AC-14.3).
  - Before the first paying tenant, a soak run of at least 100,000 interleaved units of work across at least 3 tenants, with the production pooling configuration, shows zero cross-tenant reads.
- **Security and authorisation.**
  - Three independent layers: the tenant context, which selects the tenant's database; separate databases with per-tenant database access that cannot reach another tenant's database (AC-4.4); and the automated tests and guards. No single bug leaks data.
  - Access that reaches more than one tenant database is used only by deploy-time migrations, tenant database creation and tests, never by tenant work at runtime (BR-9).
  - Another tenant's record answers `404`, never `403` (BR-4).
  - Fail closed is preferred to availability: if the tenant or its database cannot be resolved or reached (for example the registry or the tenant database is unreachable), the unit of work gets no tenant data and a neutral error. It never falls back to another database.
- **Compliance (processor role, Q13).**
  - Isolation is the technical control behind the data processing agreement: tenant data is processed only inside that tenant's context and stored only in that tenant's database.
  - Log lines carry the tenant identifier (US-12), so the platform can extract the processing records of one tenant for an audit or a data-subject request.
  - The quality gate results of every production release are kept as evidence of the isolation controls (Q-5).
  - For the house tenant's data, our company is the controller, not a processor (ADR-0007 §2). The isolation rules are the same.
  - Data residency (Q31) is not addressed here. A database per tenant keeps it possible (Q-15).
- **Availability, i18n, accessibility.**
  - An unreachable tenant database affects only that tenant (AC-23.5, AC-23.6, AC-7.2). A failed schema rollout for one tenant affects only that tenant (AC-24.2, AC-24.5).
  - There is no tenant-facing UI in this feature. The `404` responses and the neutral error are the framework's standard ones.
  - Log and error messages are in English (ADR-0003).

## 8. UI flow (sketch)

- **Pages / screens:** none. This is a platform feature. Its observable surfaces are HTTP statuses, stored rows in the central and tenant databases, queued and failed jobs, cache, storage and channel behaviour, log lines, quality-gate results, and the schema rollout's report and version list (console command).
- **Error and empty states:**
  - Another tenant's record, or a tenant-scoped route with no tenant: `404`, identical to a nonexistent record.
  - A reference to another tenant's record in a request's input: `422`, "not found".
  - A tenant list with no records of the current tenant: an empty list, even when other tenants have records.
  - A tenant whose database is missing from the registry, unreachable, or behind the release's schema: a neutral error, the same for every tenant (Q-13).
  - A tenant-scoped job without a tenant: refused at dispatch, or failed with a "missing tenant" reason at the worker. A job whose tenant database is unavailable: retried or failed with a "database unavailable" reason.
  - A console command without a tenant: non-zero exit with an error message.
  - A schema rollout with failures: non-zero exit and a report that names each failed tenant.

## 9. Open questions

| # | Question | Who answers | Answer |
|---|---|---|---|
| Q-1 | **Blocks G1.** **Identity scope of F-001.** US-17 needs identity kinds (operator, staff, end user), end-user accounts in each tenant database and staff memberships in the central database to exist as data, but the sign-in, invitation and registration flows belong to COR-03, ADM-01 and CUS-01. Does F-001 deliver this identity data and its isolation rules (no screens, no sign-in), or do the US-17 ACs move to ADM-01 and CUS-01? *Assumed: F-001 delivers them, because the isolation helper and the channel checks (US-10) need them, and it settles A-2 early.* | Product owner, with the tech lead | Yes (product owner, 2026-12-03). F-001 delivers the identity data and its isolation rules, without screens or sign-in. |
| Q-2 | End-user accounts and defence in depth: must end-user accounts get the same protection as other tenant data? | Product owner, with the tech lead | **Answered 2026-12-03 by the Q-10 layout.** Customer and learner accounts live in the tenant's database, so they get the same protection as all other tenant data. `domain-model.md` A-2 (one platform-level identity store with end users in it) is superseded for end users; staff identities and operators stay central. |
| Q-3 | Confirm the overhead budget in §7: at most 2 ms at p95 and one extra database round trip per unit of work for an open tenant database, and at most 5 % p95 regression on the reference route. | Product owner, with the tech lead | |
| Q-4 | Should fail-closed events in production (US-22) also raise an alert to whoever is on call, or only be logged and counted? *Assumed: logged and counted; an alert when an attempt to reach another tenant's database or the central database is refused (AC-22.2), because it means a bug that the application layer missed; and an alert when a tenant database is unreachable or a rollout fails, because that tenant is down.* | Product owner, with the tech lead | |
| Q-5 | Does the data processing agreement (Q13) describe the isolation controls, and how long must the evidence (quality-gate results per production release) be kept? *Assumed: described in general terms, evidence kept for 12 months.* | Legal, with the product owner | |
| Q-6 | No external search engine is chosen yet. F-001 proves search isolation on the configured database search engine. Any later engine must pass AC-11.1 and AC-11.2 before it is adopted. Is that acceptable? | Tech lead | |
| Q-7 | Do child and pivot tables count as covered for the coverage gate (US-20) when their parent resource's cross-tenant helper call also checks them? *Assumed: yes, if the helper call names them.* | Tech lead | |
| Q-8 | Until COR-05 exists, local and preview environments seed their demo tenants (ADR-0006), with their databases, through the US-21 creation path. Do they switch to `ProvisionTenant` when COR-05 lands? *Assumed: yes. US-21 then stays for tests only.* | Tech lead | |
| Q-9 | Log lines and traces carry tenant identifiers and are shipped to an observability provider. Is that provider on the sub-processor list (Q13)? *Assumed: yes. A tenant identifier is not personal data, but the logs may hold other data.* | Legal | |
| Q-10 | Database layout: shared pool, database per tenant, or a hybrid? | Product owner, with the tech lead | **Answered 2026-12-03.** One central database plus one database per tenant, from day one. The central database holds the control plane (tenant registry, domains, plans, entitlements, operators, staff identities with memberships). Each tenant database holds all of that tenant's data, including customer and learner accounts, with no tenant column. The app finds each tenant's database through the central registry. Recorded in ADR-0008; ADR-0004's data-placement parts are superseded. |
| Q-11 | **Decide at G1 (approving this document accepts the proposal).** **Schema rollout scope.** Proposed: rollout is a Must story inside F-001 (US-24, in F-001a), not a separate item, because the second feature that adds a tenant migration already needs it, and US-21 and US-18 build the same tenant-migration machinery. The alternative is a new Core item owned by the product manager, delivered before the first feature that adds a tenant migration. Also confirm AC-24.5: a tenant whose database is behind the release's schema gets a neutral error until its rollout succeeds, rather than running new code against an old schema. | Product owner, with the tech lead | Yes (product owner, 2026-12-03). The schema rollout stays in F-001 as US-24 (F-001a), and AC-24.5 is confirmed. |
| Q-12 | **Needed before stage 2; the assumed values are used if there is no answer.** Confirm the scale and performance targets in §7: 200 tenant databases per deployment with up to 50 active at once; at most 100 ms at p95 added for a tenant's first unit of work in a process; a rollout of 200 tenants within 10 minutes; at most 1 s at p95 to create a test tenant with its database. | Product owner, with the tech lead | Accepted (product owner, 2026-12-03). The targets in §7 apply as written. |
| Q-13 | What does the neutral error for a tenant whose database is missing, unreachable or behind look like to a shopper or learner? *Assumed: `503` "temporarily unavailable", the same for every tenant, because a `404` would tell visitors and search engines that the shop does not exist. COR-02 owns the page itself.* | Product owner | |
| Q-14 | AC-4.8 assumes that the database access used for tenant work cannot read the central database at all, so central data reaches tenant work only through platform contracts. Is that workable, or must tenant work read some central data directly (in which case AC-4.8 is withdrawn and AC-23.7 and AC-23.8 remain the only controls)? *Assumed: workable.* | Tech lead (ADR-0008) | |
| Q-15 | **Catalogue follow-ups for the product manager (not blocking F-001).** COR-23 "Dedicated database (silo) tenants" assumes a shared pool and no longer fits: reword it (for example as placing a tenant database on a dedicated server or region, for data residency, Q31) or retire it. COR-15 and COR-16 now own per-tenant backup, restore, export and deletion as database-level operations (BR-18); their wording and `domain-model.md` A-2 need updating. The glossary needs "central database" and "tenant database". | Product manager | |

## 10. Approval
- [x] Approved by the product owner on 2026-12-03 (G1), with Q-1 yes, Q-11 yes, Q-12 accepted, and the F-001a / F-001b split.
