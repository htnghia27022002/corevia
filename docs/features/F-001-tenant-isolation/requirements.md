---
feature: F-001-tenant-isolation
title: Tenant model and data isolation
stage: requirements
status: draft            # draft | approved
owner: business-analyst
updated: 2026-12-03
---

# F-001 Tenant model and data isolation — Requirements

Catalogue item **COR-01** (Must, MVP, milestone M1, first item in the delivery order). Constraints: ADR-0004 (tenancy, accepted), ADR-0005 (modules, accepted), ADR-0006 (deployment, accepted), ADR-0007 (control plane and house tenant, accepted). Identity rules: D17 / Q33 (accepted as proposed on 2026-12-03).

**Storage-agnostic.** The product owner is reconsidering the database layout (Q-10): a separate central database for the control plane, with tenant data either in a shared pooled database or in one database per tenant, or a mix. ADR-0004 may be revised. These requirements therefore state guarantees and observable behaviour that must hold for **any** of these layouts. They do not require a particular mechanism (such as row-level security) or a shared database. "Enforcement below the application query layer" means a control that still separates tenants when application code forgets its tenant filter: for example database policies in a shared database, or physically separate databases.

## 1. Context & goals

- **Problem to solve.**
  - Corevia runs many client companies (tenants) on one deployment. Their data may share a database or sit in separate databases (Q-10). One tenant must never see, reach, change or infer another tenant's data. Vision principle 3 makes isolation a product feature.
  - Most code is written by AI agents that copy the nearest pattern. Isolation therefore cannot depend on every developer remembering a tenant filter. It must hold by default, fail closed when something is forgotten, and be proven by automated tests in every later feature.
  - Today the application is the single-tenant skeleton: one `users` table, no tenant concept, and no isolation tooling. Every later feature (46 MVP items) is built and tested inside a tenant, so this feature comes first.
  - Our company is the data **processor** for tenants' customer data (Q13). Isolation is the technical control behind the processing agreement and behind the promise that operators cannot browse tenant data (ADR-0007 §4).
- **Business goals and success metrics.**
  - **The same isolation test suite passes for tenants in a shared database and in a dedicated one** (leading, US-23).
  - **Zero cross-tenant data exposure incidents in production** (lagging). It is also an entry criterion for self-service signup: "no isolation incident in the last six months" (Q42).
  - **100 % of tenant-owned tables** pass the schema guard and are covered by at least one cross-tenant test, on every merge to the main branch from F-001 on (leading, measured by the quality gate).
  - **100 % of job types** are classified as tenant-scoped or platform-level on every merge (leading, measured by the quality gate).
  - **Adding isolation proof to a new resource takes one helper call** in its feature test, plus the fixture that creates the record (leading, checked in review of the first three features after F-001).
  - **Isolation overhead stays within the budget** in §7, measured by the ADR-0006 load test before the first paying tenant (leading).
- **Sizing note.** This is a large foundation item (23 stories). If it does not fit one pass, the proposed split is **F-001a** (US-1 to US-7, US-14 to US-21 and US-23: the model, the database, background work, data placement and the test tooling) and **F-001b** (US-8 to US-13 and US-22: cache, files, broadcasts, search, logs and traces). Both halves are Must for M1, except the Should stories.

## 2. Scope

**In scope**
- The **tenant** as a concept: a registry entry that every tenant-owned record belongs to, for life.
- The **tenant context**: every unit of work (request, job, queued listener, workflow step, per-tenant scheduled run, console command) runs for exactly one tenant, or for none.
- **Fail closed**: with no tenant context, tenant-owned data reads as empty and writes are refused.
- Isolation guarantees on every channel:
  - database rows, with enforcement below the application query layer as defence in depth, so that a missing filter in application code cannot expose another tenant's data;
  - requests and route-model lookups (another tenant's record answers `404`);
  - queued jobs, queued listeners, workflows, scheduled tasks and console commands;
  - cache entries, rate-limit counters and locks;
  - stored files;
  - broadcasts and channel authorisation;
  - search;
  - logs and traces that carry the tenant.
- Isolation under **concurrency and connection pooling**.
- The **platform-level vs tenant-owned** distinction, with an allow-list of platform-level tables and of platform-level job types, each entry with a reason.
- Isolation that holds whatever the tenant's **status**, including suspended and deleted tenants.
- The **house tenant** isolated exactly like every other tenant (ADR-0007 §2).
- The **identity rules of D17**, only as far as they affect isolation: end-user accounts per tenant, platform-level staff identities that reach a tenant only through a membership, operators without memberships. See Q-1.
- **Cross-tenant test tooling** that every later feature uses: the cross-tenant helper, the schema guard, the job registry guard, the coverage gate, and a check that the test database really enforces isolation.
- A **minimal way to create tenants for tests and local seeding**, which is not a production provisioning path.
- **Per-tenant data placement**: a design in which each tenant's data can be placed in a shared database or a dedicated one, chosen per tenant, with the same guarantees in both (BR-13, US-23).

**Out of scope**
- Resolving the tenant from a host, a path or an API credential, reserved host names, and the neutral page for unknown tenants: **COR-02**. F-001 provides the tenant context that COR-02 fills; its ACs establish the tenant directly in tests.
- The operator console, operator sign-in, MFA and the platform audit: **COR-03**.
- Plans, module entitlements and the `RequireModule` check: **COR-04**.
- Production tenant creation, the single idempotent `ProvisionTenant` entry point and reserved slugs: **COR-05**.
- The shared Contact record: **COR-06**.
- Lifecycle transitions (trial, suspension, cancellation, purge) and what each status means for each surface (for example a read-only back office when suspended): **COR-08**, `state-machines.md` §1. F-001 only guarantees that isolation does not depend on the status.
- Operator roles and impersonation: **COR-12** and **COR-13**.
- Aggregated platform metrics, the operator's only other cross-tenant read path: **COR-26**.
- Per-tenant rate limits and fair use (noisy neighbours): **COR-14**. F-001 only guarantees that rate-limit counters are kept per tenant.
- Tenant data export and deletion: **COR-15**, **COR-16**.
- House tenant setup, its internal plan and the "at most one house tenant" rule: **COR-25**.
- Sign-in, invitation and registration flows for staff and end users: **ADM-01**, **CUS-01**.
- **Operating dedicated databases in production** (COR-23, R3+): the operator task that places an enterprise tenant in its own database, and the tooling that moves a tenant between a shared and a dedicated database. F-001 must not prevent either (BR-13). US-23 only proves that the tenant context and the test tooling work when tenants sit in different databases.
- Choosing the database layout itself (Q-10, a revision of ADR-0004).
- Choosing an external search engine. F-001 proves search isolation on the configured database search engine (Q-6).

## 3. Actors

| Actor | Description | Permissions |
|---|---|---|
| Platform (system) | The application itself: request handling, workers, scheduler, real-time server | Runs every unit of work for exactly one tenant, or for none. Never bypasses the enforcement below the application query layer at runtime. |
| Platform developer | A human developer or an AI agent who builds features on the platform | Uses the tenant context, the test helpers and the guards. Cannot merge a tenant-owned table or job type that the guards reject. |
| Code reviewer / QA engineer | Reviews diffs (stage 3b) and verifies features (stage 4) | Relies on the quality gate results as evidence of isolation |
| Platform operator | Our company's staff in the control plane | Platform-level data only. No tenant membership and no tenant data access in F-001 (impersonation is COR-13). |
| Tenant (data controller) | A client company, represented by its tenant admin | Owns its data. Expects that no other tenant and no operator can reach it. |
| Tenant staff | A platform-level staff identity with memberships in one or more tenants (D17) | Reaches a tenant's data only through an active membership in that tenant |
| End user | A customer or learner, with an account that belongs to one tenant (D17) | Reaches only their own tenant's data, within that tenant's rules |

## 4. User stories

| ID | As a… | I want… | So that… | Priority (MoSCoW) |
|---|---|---|---|---|
| US-1 | tenant admin | every record of my business to belong to my tenant, for its whole life | no other tenant can ever claim or receive it | Must |
| US-2 | platform developer | code that runs without a tenant to see no tenant data and to store nothing | a forgotten tenant context fails safe instead of leaking or mixing data | Must |
| US-3 | tenant admin | another tenant's records to be unreachable through any request, even by guessing IDs | my staff and customers can only work with my data, and cannot learn that other records exist | Must |
| US-4 | tenant admin | enforcement below the application query layer to block cross-tenant access when application code forgets the filter | one coding mistake cannot expose my data | Must |
| US-5 | tenant admin | business values that must be unique (a slug, an email) to be unique only within my tenant | I can use any name or email without colliding with, or learning about, other tenants | Must |
| US-6 | platform developer | jobs, queued listeners and workflows to run in the tenant they were started for | background work never reads or writes another tenant's data | Must |
| US-7 | platform operator | per-tenant scheduled work and console commands to run tenant by tenant | maintenance for one tenant never touches another, and one tenant's failure does not stop the others | Must |
| US-8 | tenant admin | cached data, rate-limit counters and locks to be kept per tenant | another tenant can neither read my cached data nor use up my limits | Must |
| US-9 | tenant admin | my stored files to be reachable only within my tenant | my documents, images and course files never appear for another tenant | Must |
| US-10 | end user or tenant staff | real-time updates for a tenant to reach only people who belong to that tenant | live order or attempt updates never reach another tenant's users | Must |
| US-11 | end user or tenant staff | search to return only my tenant's records | search never reveals another tenant's products, courses or contacts | Must |
| US-12 | platform operator | every log line written for a tenant to name that tenant | incidents and processing records can be traced and extracted per tenant | Must |
| US-13 | platform operator | every trace written for a tenant to name that tenant | performance problems can be traced to one tenant | Should |
| US-14 | tenant admin | isolation to hold under heavy concurrent load and reused (pooled) database connections | busy periods on other tenants cannot leak their context into my requests | Must |
| US-15 | tenant admin | my data to stay isolated whatever my tenant's status | a suspended, cancelled or deleted tenant is never a gap in isolation | Must |
| US-16 | platform operator | the house tenant to be isolated exactly like every client tenant | our own business data is protected the same way, and the platform has no special back door | Must |
| US-17 | tenant admin | accounts and staff access to follow the platform identity rules (D17) | my customers are my own, and staff reach my tenant only when I gave them a membership | Must |
| US-18 | code reviewer | the quality gate to reject a table that is neither isolated per tenant nor declared platform-level with a reason | no unprotected table reaches the main branch | Must |
| US-19 | platform developer | one helper that proves a resource is isolated across tenants | every feature can prove isolation with almost no extra test code | Must |
| US-20 | QA engineer | the quality gate to fail when a tenant-owned table has no cross-tenant test | "every feature includes a cross-tenant test" is enforced, not just written down | Must |
| US-21 | platform developer | a minimal way to create tenants in tests and local seeds | I can write isolation tests before production provisioning (COR-05) exists | Must |
| US-22 | platform operator | attempts to use tenant data without a tenant, or across tenants, to be logged | silent fail-closed results do not hide bugs | Should |
| US-23 | platform operator | each tenant's data to be placeable in a shared or a dedicated database, with identical guarantees | enterprise or data-residency clients can get a dedicated database, and a tenant can be moved later, without changing features | Must |

## 5. Acceptance criteria

Each criterion must be verifiable by a feature test or a direct component test (AGENTS.md). Until COR-02 exists, "a request in tenant B's context" means a request to a test-only, tenant-scoped route for which the test establishes tenant B directly. "Record R of tenant A" means a record in any tenant-owned table; F-001 may use a test-only fixture table, which the architect chooses. Every AC runs with the enforcement below the application query layer switched on (AC-4.6). "A raw database statement" means a statement that bypasses the application's tenant-aware data access but runs with the application's runtime database access. Every AC must hold whether tenants A and B share a database or not (Q-10, US-23).

### US-1 Every tenant-owned record belongs to exactly one tenant
- **AC-1.1** — Given a unit of work in tenant A's context, When code creates a tenant-owned record without stating a tenant, Then the stored record belongs to tenant A.
- **AC-1.2** — Given a unit of work in tenant A's context, When code creates a tenant-owned record that states tenant B as its owner, Then the write is refused and no record is stored.
- **AC-1.3** — Given record R of tenant A, When code in tenant A's context changes R's owning tenant to tenant B, Then the change is refused and R still belongs to tenant A.
- **AC-1.4** — Given a unit of work in tenant A's context, When code asks for the current tenant, Then it gets tenant A.
- **AC-1.5** — Given a unit of work with no tenant context, When code asks for the current tenant, Then it gets an explicit "no tenant" answer that equals no existing tenant, including the house tenant.
- **AC-1.6** — Given a unit of work in tenant A's context, When code tries to enter tenant B's context inside it, Then the attempt fails with an error and no tenant B data is read or written. *(assumption: one unit of work never switches tenants; cross-tenant work is a fan-out of separate units, BR-7)*

### US-2 Fail closed without a tenant context
- **AC-2.1** — Given records of tenants A and B exist, When code with no tenant context reads a tenant-owned table, Then it gets zero rows.
- **AC-2.2** — Given no tenant context, When code writes a new record to a tenant-owned table, Then the write is refused and nothing is stored.
- **AC-2.3** — Given record R of tenant A and no tenant context, When code updates or deletes R by its ID, Then zero rows change and R is unchanged.
- **AC-2.4** — Given a route declared tenant-scoped, When a request reaches it and no tenant has been established for the request, Then the response is `404` and no tenant-owned data is read.
- **AC-2.5** — Given no tenant context, When platform-level code reads platform-level data (for example the tenant registry), Then it gets the data normally.

### US-3 Requests and route-model lookups
- **AC-3.1** — Given record R of tenant A, When a request in tenant B's context asks to show R by its ID, Then the response is `404`.
- **AC-3.2** — Given record R of tenant A, When a request in tenant B's context asks to update R by its ID, Then the response is `404` and R is unchanged.
- **AC-3.3** — Given record R of tenant A, When a request in tenant B's context asks to delete R by its ID, Then the response is `404` and R still exists.
- **AC-3.4** — Given records of tenants A and B, When a request in tenant B's context lists the resource, Then the response contains only tenant B's records and its total count equals tenant B's record count.
- **AC-3.5** — Given record R of tenant A and an ID that exists in no tenant, When a request in tenant B's context asks for each, Then both responses have the same status (`404`) and the same body.
- **AC-3.6** — Given record R of tenant A, When a request in tenant B's context submits R's ID as a reference in its input (for example as the parent of a new record), Then the request fails validation as "not found" (`422`) and nothing is stored.
- **AC-3.7** — Given a tenant-scoped request in tenant A's context that writes a record and then ends with a server error (status `500` or higher), When the response has been sent, Then the record is not stored. *(depends on ADR-0004 verification item V1)*

### US-4 Defence in depth below the application query layer
- **AC-4.1** — Given records of tenant A, When code in tenant B's context reads the tenant-owned table with a query that has no application-level tenant filter, Then it gets zero of tenant A's rows.
- **AC-4.2** — Given a unit of work in tenant B's context, When code writes a row that names tenant A as its owner through a raw database statement, Then a read in tenant A's context never returns that row.
- **AC-4.3** — Given record R of tenant A, When code in tenant B's context updates or deletes R by its ID through a raw database statement, Then zero rows are affected and R is unchanged.
- **AC-4.4** — Given the database access used by the running application (web, workers, scheduler), When the quality gate inspects its privileges, Then it cannot switch off or bypass the enforcement below the application query layer. Only deploy-time migrations may.
- **AC-4.5** — Given code that sets the current tenant on a database connection so that the setting can outlive one unit of work, When the quality gate runs, Then it fails and names the file and line.
- **AC-4.6** — Given a test environment whose database access would bypass the enforcement below the application query layer, When the test suite runs, Then a self-check fails the suite instead of letting isolation tests pass unenforced.

### US-5 Uniqueness per tenant
- **AC-5.1** — Given tenant A has a record with the unique business value "summer-sale", When tenant B creates a record with "summer-sale", Then the record is stored.
- **AC-5.2** — Given tenant A has a record with "summer-sale", When tenant A creates a second record with "summer-sale", Then the creation is refused with a validation error on that field (`422` over HTTP) and nothing is stored.
- **AC-5.3** — Given two concurrent requests in tenant A's context that each create a record with "summer-sale", When both complete, Then exactly one record is stored and the other request gets the validation error.
- **AC-5.4** — Given tenant A has a record with "summer-sale", When a uniqueness validation for "summer-sale" runs in tenant B's context, Then it passes, and nothing in the response reveals that tenant A uses the value.

### US-6 Jobs, queued listeners, workflows and background work
- **AC-6.1** — Given a tenant-scoped job dispatched in tenant A's context, When a worker runs it, Then it reads and writes only tenant A's data and sees zero of tenant B's rows.
- **AC-6.2** — Given no tenant context, When code dispatches a tenant-scoped job without naming a tenant, Then the dispatch fails with an error and no job is queued.
- **AC-6.3** — Given a tenant-scoped job that reaches a worker without a tenant, When the worker handles it, Then the job's work does not run, the job ends as failed with a reason that names the missing tenant, and no tenant data is read or written.
- **AC-6.4** — Given an event raised in tenant A's context, When a queued listener handles it, Then the listener sees only tenant A's data.
- **AC-6.5** — Given a workflow started for tenant A, When each of its steps runs, including a step that runs after the workflow resumes from a wait, Then each step sees only tenant A's data.
- **AC-6.6** — Given a job type that is neither tenant-scoped nor on the platform-job allow-list, When the quality gate runs, Then it fails and names the job type.
- **AC-6.7** — Given a request in tenant A's context that starts work outside its own unit of work (background work, a goroutine, or work outside the request transaction) without re-entering tenant A, When that work reads tenant-owned data, Then it gets zero rows.

### US-7 Scheduled tasks and console commands
- **AC-7.1** — Given eligible tenants A and B (BR-11) and a per-tenant scheduled task, When the task runs once, Then exactly one unit of work runs for A and exactly one for B, each in its own tenant's context.
- **AC-7.2** — Given a per-tenant scheduled task whose unit of work for tenant A fails, When the task runs, Then the unit of work for tenant B still completes.
- **AC-7.3** — Given tenant C is suspended, When a per-tenant scheduled task runs, Then no unit of work runs for tenant C, unless the task declares that it also runs for suspended tenants.
- **AC-7.4** — Given a platform-level scheduled task (no tenant context), When it reads a tenant-owned table, Then it gets zero rows.
- **AC-7.5** — Given a console command that works on tenant data, When it is run without naming a tenant, Then it exits with a non-zero status and an error message, and no data changes.
- **AC-7.6** — Given a console command that works on tenant data, When it is run naming tenant A, Then it reads and changes only tenant A's data.

### US-8 Cache, rate limits and locks
- **AC-8.1** — Given tenant A has cached a value under the key "menu", When code in tenant B's context reads "menu", Then it gets a cache miss.
- **AC-8.2** — Given tenants A and B each cached a different value under "menu", When each reads "menu" in its own context, Then each gets its own value.
- **AC-8.3** — Given tenant A has cached "menu", When code in tenant B's context forgets "menu", Then tenant A's value is still cached.
- **AC-8.4** — Given tenant A has used up the limit of the named rate limiter "login", When code in tenant B's context hits "login", Then tenant B is allowed.
- **AC-8.5** — Given tenant A holds the lock named "reindex", When code in tenant B's context acquires "reindex", Then tenant B gets the lock.

### US-9 Stored files
- **AC-9.1** — Given tenant A stored a file at the logical path "logo.png", When code in tenant B's context reads "logo.png", Then the file is not found.
- **AC-9.2** — Given tenant A stored a file, When the storage is inspected, Then the file is under tenant A's own location (`tenants/{A}/…`, ADR-0004).
- **AC-9.3** — Given tenants A and B each stored files, When code in tenant B's context lists its files, Then the list contains only tenant B's files.
- **AC-9.4** — Given a unit of work in tenant B's context, When code reads or writes a logical path that resolves outside tenant B's location (for example "../{A}/logo.png"), Then the operation is refused and no file is read or written.

### US-10 Broadcasts and channels
- **AC-10.1** — Given an event broadcast from tenant A's context, When the broadcast is sent, Then it goes only to channels whose name belongs to tenant A.
- **AC-10.2** — Given a signed-in user with no active membership and no end-user account in tenant A, When the user asks to join one of tenant A's private channels, Then authorisation is denied.
- **AC-10.3** — Given a staff user with an active membership in tenant A, When the user asks to join one of tenant A's private channels, Then authorisation is granted (feature-level rules can still narrow it).

### US-11 Search
- **AC-11.1** — Given tenants A and B both have searchable records that match the term "yoga", When a search for "yoga" runs in tenant B's context, Then the results contain only tenant B's records.
- **AC-11.2** — Given searchable records of tenants A and B, When a search runs with no tenant context, Then it returns no results.

### US-12 Logs
- **AC-12.1** — Given a unit of work in tenant A's context, When code writes a log line, Then the line has a tenant field equal to tenant A's identifier.
- **AC-12.2** — Given a job dispatched in tenant A's context, When the job writes a log line on a worker, Then the line has a tenant field equal to tenant A's identifier.
- **AC-12.3** — Given a unit of work with no tenant context, When code writes a log line, Then the line names no tenant.

### US-13 Traces
- **AC-13.1** — Given a unit of work in tenant A's context, When a trace span is recorded, Then the span carries a tenant attribute equal to tenant A's identifier.

### US-14 Concurrency and connection pooling
- **AC-14.1** — Given 1,000 units of work interleaved across tenants A, B and C, with each database connection pool limited to one connection, When they all run, Then every unit sees only its own tenant's rows and zero cross-tenant reads occur.
- **AC-14.2** — Given a unit of work for tenant A has finished on a pooled connection, When the next unit of work with no tenant context runs on the same connection, Then it reads zero tenant-owned rows.
- **AC-14.3** — Given a unit of work for tenant A fails and rolls back on a pooled connection, When the next unit of work for tenant B runs on the same connection, Then it sees only tenant B's rows.

### US-15 Isolation whatever the tenant's status
- **AC-15.1** — Given tenant A is suspended, When code in tenant B's context reads the tenant-owned table, Then it gets zero of tenant A's rows.
- **AC-15.2** — Given tenant A is cancelled, When code in tenant B's context reads the tenant-owned table, Then it gets zero of tenant A's rows.
- **AC-15.3** — Given tenant A is purged (the registry keeps only its tombstone) while some of its rows still exist, When code in tenant B's context or with no tenant context reads the tenant-owned table, Then it gets zero of tenant A's rows.
- **AC-15.4** — Given tenant A has tenant-owned records, When tenant A's status changes (for example from active to suspended), Then none of tenant A's records is changed, moved or deleted.

### US-16 The house tenant is isolated like every tenant
- **AC-16.1** — Given the house tenant H and a client tenant A, When the cross-tenant helper runs with H as the owner and A as the other tenant, and then the other way round, Then both runs pass.
- **AC-16.2** — Given records of the house tenant, When code with no tenant context reads the tenant-owned table, Then it gets zero of the house tenant's rows (the house tenant is not "tenant zero").
- **AC-16.3** — Given code under `modules/` that refers to the house-tenant flag, When the quality gate runs, Then it fails and names the file (ADR-0007 §2).

### US-17 Identity rules (D17)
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

### US-18 Platform-level vs tenant-owned tables (schema guard)
- **AC-18.1** — Given a new table that is neither set up as tenant-owned nor on the platform allow-list, When the quality gate runs, Then it fails and names the table.
- **AC-18.2** — Given a tenant-owned table that the enforcement below the application query layer does not protect, or protects with the enforcement switched off, When the quality gate runs, Then it fails and names the table.
- **AC-18.3** — Given a tenant-owned table with a unique rule that would make a value unique across tenants instead of within one tenant, When the quality gate runs, Then it fails and names the table and the rule.
- **AC-18.4** — Given a tenant-owned table that several tenants share, with no index that finds one tenant's rows without scanning other tenants' rows, When the quality gate runs, Then it fails and names the table.
- **AC-18.5** — Given a platform allow-list entry with no reason, When the quality gate runs, Then it fails and names the entry; an entry with a reason passes.

### US-19 Cross-tenant test helper
- **AC-19.1** — Given a correctly isolated tenant-owned resource, When a feature test calls the cross-tenant helper for it, Then the helper passes after asserting all of these: show, update and delete of tenant A's record from tenant B's context answer `404`; the list in tenant B's context does not contain it; a raw read in tenant B's context sees zero of tenant A's rows; and a raw write in tenant B's context that names tenant A as owner never becomes readable in tenant A's context (AC-4.2).
- **AC-19.2** — Given a resource whose show action loads the record without the tenant scope, When the helper runs, Then it fails with a message that names the action that leaked.
- **AC-19.3** — Given a tenant-owned table whose enforcement below the application query layer is switched off, When the helper runs against it, Then it fails with a message that names the table.
- **AC-19.4** — Given a tenant-owned table with no HTTP resource (for example one written only by jobs), When the helper runs in its database-only form, Then it asserts the raw read and raw write checks of AC-19.1 and passes or fails on those alone.

### US-20 Coverage gate (definition of done for every later feature)
- **AC-20.1** — Given a tenant-owned table that no cross-tenant helper call covers, When the quality gate runs, Then it fails and names the table.
- **AC-20.2** — Given every tenant-owned table is covered by at least one cross-tenant helper call, When the quality gate runs, Then the coverage check passes.
- **AC-20.3** — Given a developer runs the standard quality gate (`scripts/verify.sh`) or CI runs on a pull request, When the run finishes, Then the schema guard, the job registry guard, the house-flag check, the tenant-setting leak check (AC-4.5) and the coverage gate have all run as part of it.

### US-21 Tenants for tests and local seeding
- **AC-21.1** — Given a feature test, When the developer creates a tenant with one call and no arguments, Then a tenant exists in the registry with status `active`, a unique identifier and a unique short name.
- **AC-21.2** — Given a feature test, When the developer creates two tenants, Then they have different identifiers and different short names.
- **AC-21.3** — Given a feature test, When the developer creates a tenant marked as the house tenant, Then the registry shows it as the house tenant.
- **AC-21.4** — Given the application runs in the production environment, When the test-and-seed tenant creation is invoked, Then it fails with an error and no tenant is created.
- **AC-21.5** — Given any tenant created by this path, When its identifier is compared with the "no tenant" value, Then they differ.

### US-22 Visibility of fail-closed events
- **AC-22.1** — Given no tenant context, When code queries tenant-owned data through the application's tenant-aware data access, Then a warning log entry is written that says the tenant context is missing and names the data type, and the query returns no rows.
- **AC-22.2** — Given a unit of work in tenant B's context, When the enforcement below the application query layer refuses a write because of tenant isolation, Then an error log entry is written that names tenant B and the table, and contains no row values.

### US-23 Shared or dedicated database per tenant
- **AC-23.1** — Given tenant A recorded as placed in a dedicated database and tenant B recorded as placed in the shared database (both test databases), When a unit of work runs in each tenant's context, Then each reads and writes only in its own placement and sees only its own rows.
- **AC-23.2** — Given tenants A (dedicated) and B (shared) as in AC-23.1, When the cross-tenant helper runs with A as the owner and B as the other tenant, and then the other way round, Then both runs pass.
- **AC-23.3** — Given a tenant whose placement is not recorded, When a unit of work tries to enter its context, Then entering fails with an error and no tenant data is read or written (fail closed, never a default placement guessed at run time).
- **AC-23.4** — Given a tenant created through the US-21 path without stating a placement, When the registry is read, Then the tenant's placement is the platform default decided in Q-10.

## 6. Business rules & data

| ID | Rule |
|---|---|
| BR-1 | Every stored record is either **tenant-owned** (it belongs to exactly one tenant) or **platform-level** (on the platform allow-list, with a reason). There is no third kind. Shared framework tables (cache, sessions, jobs, workflows, feature flags) are platform-level, but every key or payload that tenant code writes to them carries the tenant (BR-8). |
| BR-2 | A tenant-owned record's tenant is set when the record is created, from the current tenant context, and never changes. Moving data between tenants is not a feature of the platform. |
| BR-3 | **No tenant context means no tenant data**: reads return nothing, and writes are refused. The "no tenant" value never designates a real tenant, including the house tenant, which is not literally tenant zero (ADR-0007 §2). |
| BR-4 | Another tenant's record is indistinguishable from a record that does not exist: `404`, never `403`, with the same body. No error message, validation message or log line shown to a tenant contains another tenant's identifiers or data. |
| BR-5 | Uniqueness of tenant business values (slugs, SKUs, emails of end users, codes) is per tenant. Values that must be unique platform-wide are platform-level data: for example the tenant short name, hosts, and the emails of staff identities and operators. |
| BR-6 | Isolation applies the same way whatever the tenant's status, plan, data placement (shared or dedicated database) or house flag. |
| BR-7 | Every unit of tenant work names exactly one tenant, explicitly, when it is started. The tenant is never guessed from ambient state when the work runs. Work across tenants is a fan-out of separate single-tenant units. |
| BR-8 | Shared infrastructure names written by tenant code include the tenant: cache keys, rate-limit keys, lock names, file locations (`tenants/{id}/…`), channel names (`t.{tenant}.…`), search filters, and feature-flag scopes (ADR-0004 checklist). |
| BR-9 | No runtime path bypasses the enforcement below the application query layer. Only deploy-time migrations may. Operators have no cross-tenant read path in F-001. The two paths that ADR-0007 §4 allows come with COR-26 (aggregated metrics) and COR-13 (impersonation), and both run inside one tenant's context. |
| BR-10 | **Identity (D17).** End-user accounts (customers, learners) belong to one tenant, and an end-user email is unique within a tenant. Staff and operators are platform-level identities, and their email is unique per kind across the platform. Staff reach a tenant only through an **active** membership in it. Operators have no memberships. A staff identity and an end-user account with the same email are distinct identities and are never interchangeable. |
| BR-11 | Per-tenant scheduled work runs by default for tenants in `trial`, `active` and `past_due`. It skips `suspended` unless the task declares otherwise, and skips every other status (`state-machines.md` §1.1). *(assumption, aligned with the state machine; COR-08 may refine it)* |
| BR-12 | The test-and-seed tenant creation (US-21) works only outside production. It is not a provisioning path. In production, `ProvisionTenant` (COR-05) is the only way to create a tenant (ADR-0007 §5.1). |
| BR-13 | **Per-tenant data placement.** The design must support placing each tenant's data in a shared database or a dedicated database, chosen per tenant and recorded in the tenant registry. It must also support moving a tenant between the two later, without changing feature code and without the tenant's identifier or records changing owner. Nothing in F-001 (the tenant context, the tooling, the guards) may assume that all tenants share one database, or that each has its own. Every guarantee in this document holds in both placements. Delivering the move (COR-23) is out of scope. |
| BR-14 | Adding a table to the platform allow-list, or a job type to the platform-job allow-list, needs a written reason and the tech lead's approval in the feature's architecture document. |
| BR-15 | Platform-level data (the tenant registry, plans, domains, operators, staff identities and memberships) may live in a database separate from tenant data (Q-10). The control plane must keep working, and tenant isolation must keep holding, whether or not it does. |

This feature has no money, stock, order or payment rules.

Data to store (conceptual, not a schema; `domain-model.md` §3 is the reference):
- **Tenant** (platform-level registry entry): a stable identifier that is never the "no tenant" value, a display name, a unique short name, a lifecycle status from the full set in `state-machines.md` §1 (F-001 only needs to set the values its tests use), the house-tenant flag, and the data placement (shared database, or which dedicated database).
- **Owning tenant** of every tenant-owned record, as a stored value or implied by the database the record lives in (Q-10).
- **Platform allow-list** of platform-level tables, each with a reason.
- **Platform-job allow-list** of job types that run without a tenant, each with a reason.
- **Identity kind** of each user (operator, staff, end user), and the owning tenant of each end-user account (see Q-1, Q-2).
- **Membership** between a staff identity and a tenant, with a status (invited, active, deactivated) (see Q-1).

## 7. Non-functional requirements

- **Performance (budget, assumption, Q-3).**
  - Establishing the tenant context adds at most **2 ms at p95** of server time per request, job or workflow step, and at most **one extra database round trip** per unit of work.
  - With isolation on, the p95 latency of the reference tenant-scoped route rises by at most **5 %** compared with the same route without isolation, at the Q20 baseline load (under 20 tenants, under 100 orders per tenant per day, under 500 simultaneous exam takers).
  - Where tenants share a table, tenant-scoped queries do not scan other tenants' rows (AC-18.4).
  - The connection budget in ADR-0006 must hold for the chosen layout. With the current ADR-0004 design, each in-flight tenant request holds one connection for its whole length. With dedicated databases, connections are needed per tenant database, so the budget must hold at the planned tenant count (under 20 tenants in year one, Q20).
  - Measured by the ADR-0006 load test (action item 4) before the first paying tenant.
- **Concurrency and pooling.**
  - Isolation holds with any pool size, including a pool of one connection (AC-14.1), and behind the production connection pooler (ADR-0004 risks, verification item V5).
  - No tenant setting on a connection outlives one unit of work (AC-4.5, AC-14.2).
  - Before the first paying tenant, a soak run of at least 100,000 interleaved units of work across at least 3 tenants, behind the production pooler configuration, shows zero cross-tenant reads.
- **Security and authorisation.**
  - Three independent layers: the application scope, enforcement below the application query layer that fails closed, and the automated tests and guards. No single bug leaks data.
  - The runtime database access cannot bypass the enforcement below the application query layer (AC-4.4). Superuser access is used only by tests and the migration identity, never by the running application.
  - Another tenant's record answers `404`, never `403` (BR-4).
  - Fail closed is preferred to availability: if the tenant cannot be established (for example the registry is unreachable), the unit of work gets no tenant data. It never falls back to unscoped access.
- **Compliance (processor role, Q13).**
  - Isolation is the technical control behind the data processing agreement: tenant data is processed only inside that tenant's context.
  - Log lines carry the tenant identifier (US-12), so the platform can extract the processing records of one tenant for an audit or a data-subject request.
  - The quality gate results of every production release are kept as evidence of the isolation controls (Q-5).
  - For the house tenant's data, our company is the controller, not a processor (ADR-0007 §2). The isolation rules are the same.
  - Data residency (Q31) is not addressed here. Per-tenant data placement (BR-13) keeps it possible.
- **Availability, i18n, accessibility.**
  - There is no tenant-facing UI in this feature. The `404` responses are the framework's standard ones.
  - Log and error messages are in English (ADR-0003).

## 8. UI flow (sketch)

- **Pages / screens:** none. This is a platform feature. Its observable surfaces are HTTP statuses, stored rows, queued and failed jobs, cache, storage and channel behaviour, log lines and quality-gate results.
- **Error and empty states:**
  - Another tenant's record, or a tenant-scoped route with no tenant: `404`, identical to a nonexistent record.
  - A reference to another tenant's record in a request's input: `422`, "not found".
  - A tenant list with no records of the current tenant: an empty list, even when other tenants have records.
  - A tenant-scoped job without a tenant: refused at dispatch, or failed with a "missing tenant" reason at the worker.
  - A console command without a tenant: non-zero exit with an error message.

## 9. Open questions

| # | Question | Who answers | Answer |
|---|---|---|---|
| Q-1 | **Blocks G1.** **Identity scope of F-001.** US-17 needs identity kinds (operator, staff, end user), tenant-owned end-user accounts and staff memberships to exist as data, but the sign-in, invitation and registration flows belong to COR-03, ADM-01 and CUS-01. Does F-001 deliver this identity data and its isolation rules (no screens, no sign-in), or do the US-17 ACs move to ADM-01 and CUS-01? *Assumed: F-001 delivers them, because the isolation helper and the channel checks (US-10) need them, and it settles A-2 early.* | Product owner, with the tech lead | |
| Q-2 | **Blocks G1.** **End-user accounts and defence in depth.** `domain-model.md` A-2 proposes one platform-level identity store that mixes staff and operators with tenant-owned end-user accounts, protected only by application checks, host-only cookies and a post-load tenant check. That leaves end-user accounts without the enforcement below the application query layer that COR-01 promises for all other tenant data. Must end-user accounts get the same enforcement as other tenant data, for example by living with the tenant's data rather than in the central identity store (which the Q-10 layout may make natural)? Or does the product owner accept the exception? *Assumed: end-user accounts get the same enforcement as other tenant data, unless the architect shows it is not workable for the chosen layout. In that case the exception is accepted, and US-17 is covered by the cross-tenant helper at the application level.* | Product owner, with the tech lead | |
| Q-3 | Confirm the overhead budget in §7: at most 2 ms at p95 and one extra database round trip per unit of work, and at most 5 % p95 regression on the reference route. | Product owner, with the tech lead | |
| Q-4 | Should fail-closed events in production (US-22) also raise an alert to whoever is on call, or only be logged and counted? *Assumed: logged and counted; an alert when the enforcement below the application query layer refuses a write (AC-22.2) in production, because it means a bug that the application layer missed.* | Product owner, with the tech lead | |
| Q-5 | Does the data processing agreement (Q13) describe the isolation controls, and how long must the evidence (quality-gate results per production release) be kept? *Assumed: described in general terms, evidence kept for 12 months.* | Legal, with the product owner | |
| Q-6 | No external search engine is chosen yet. F-001 proves search isolation on the configured database search engine. Any later engine must pass AC-11.1 and AC-11.2 before it is adopted. Is that acceptable? | Tech lead | |
| Q-7 | Do child and pivot tables count as covered for the coverage gate (US-20) when their parent resource's cross-tenant helper call also checks them? *Assumed: yes, if the helper call names them.* | Tech lead | |
| Q-8 | Until COR-05 exists, local and preview environments seed their demo tenants (ADR-0006) through the US-21 creation path. Do they switch to `ProvisionTenant` when COR-05 lands? *Assumed: yes. US-21 then stays for tests only.* | Tech lead | |
| Q-10 | **Blocks design (stage 2).** **Database layout:** shared pool, database per tenant, or a hybrid, with a separate central database for the control plane (tenants, plans, domains, operators, and staff identities with memberships). Which placement is the default for a new tenant? Decided in a revision of ADR-0004 before stage 2. These requirements are written to hold for every option (BR-13, BR-15, US-23). G1 can be given before the answer, but architecture cannot start without it. | Product owner, with the tech lead (ADR-0004 revision) | |
| Q-9 | Log lines and traces carry tenant identifiers and are shipped to an observability provider. Is that provider on the sub-processor list (Q13)? *Assumed: yes. A tenant identifier is not personal data, but the logs may hold other data.* | Legal | |

## 10. Approval
- [ ] Approved by the product owner (set `status: approved` once approved)
