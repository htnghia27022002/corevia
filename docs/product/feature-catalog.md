# Feature catalogue (draft, for product owner approval)

Owned by the `product-manager` agent. This is the complete list of candidate features for **a multi-tenant, modular business platform** sold as SaaS (see `vision.md`). Tenants subscribe to plans, and each plan entitles the tenant to a set of modules. The first modules are Commerce (storefront, catalog, orders, payments, warehouse and shipping), CMS, Learning and Assessment. CRM, TMS and Ticketing are future modules.

The product owner reviews this catalogue and fills in the "Decision" column. The delivery backlog (`backlog.md`) and all further documentation are derived from the approved catalogue. Nothing in this file is approved yet, except the strategic decisions marked "Decided" below.

## Changes in this revision (2026-12-03: central database plus one database per tenant)

One product-owner decision, **D23** (see "Decisions behind the MVP"), recorded by the tech-architect in **ADR-0008**:
- **Database layout.** One **central database** holds the control plane (tenant registry with the location of each tenant's database, domains, plans, entitlements, operators, staff identities with memberships, billing, platform audit, usage metrics). Each tenant has its own **tenant database** for all of its data, including customer and learner accounts. Tenant databases have no `tenant_id`; the application loads the right database from the central registry. This supersedes the data-placement part of D9 and ADR-0004 (pooled database with row-level security by default, silo for enterprise).
- **Reworded**: COR-01 (isolation by separate databases), COR-02 (resolution through the central registry), COR-05 (provisioning creates and migrates the tenant database), COR-08, COR-13, COR-14, COR-15 and COR-16 (export and purge are database-level operations), COR-25, COR-26, and COR-23, which becomes "Tenant database placement and cluster moves" (data residency is now "place the tenant's database in a region or cluster"; the pool/silo move is gone because every tenant already has its own database).
- **New item COR-27 "Tenant schema rollout"** (MVP, Must): every deploy migrates all tenant databases, each tenant's schema version is visible in the console, and a failure in one tenant's database is isolated. It is delivered with F-001 (story US-24 in F-001a) unless F-001's Q-11 splits it out at G1. The MVP grows by this one item (46 → 47).
- MVP staging run (c) no longer refers to row-level security. D8, D18, Q2, Q31 and Q35 updated. New open questions Q44–Q46.

## Previous revision (2026-12-03: control plane, house tenant, self-service last)

Two product-owner decisions, D21 and D22 (see "Decisions behind the MVP"), both recorded in ADR-0007:
- **Control plane and house tenant (D21, ADR-0007).** COR-03 is now the operator console on the central domain (`admin.<platform-domain>`), built in Platform Core, with operator MFA, short sessions, an optional IP allow-list and a platform audit **from the MVP**. Operator MFA moved from ADM-09 (R2) into COR-03. The operator's own business runs as the **house tenant**, new item **COR-25** (MVP). Tenant billing sits behind a **Core billing contract** (COR-10, R2), with an external billing provider first (COR-11). The operator's only cross-tenant access is aggregated read-only metrics, new item **COR-26** (R2), and audited, time-limited impersonation (COR-13, reworded).
- **Self-service signup is delivered last (D22).** New release wave **SS, after R3**, and new domain **Self-service signup (SIGN), `SIGN-01`–`SIGN-12`**, in Platform Core. COR-24 "Self-service sign-up and trial" is removed and replaced by the SIGN items.
- **Extension points folded into existing MVP items**, so that SS needs no rework later: COR-05 becomes the single, idempotent provisioning entry point (`ProvisionTenant`) with a lifecycle status from day one, including `pending_verification`, `pending_payment` and `trial`. COR-04 plans carry public-facing fields. COR-02 reserves the platform host names. The MVP grows by one item (COR-25).
- **Reworded to match ADR-0007**: COR-02, COR-03, COR-04, COR-05, COR-08, COR-09, COR-10, COR-11, COR-12, COR-13, COR-15, COR-16, COR-20, ADM-09.
- New open questions Q39–Q43. Q13, Q29, Q30, Q32 and Q35 updated.

## Earlier revision (multi-tenant SaaS pivot)

- New domain **Platform Core (SaaS), `COR-01`–`COR-24`**: tenancy, domains, plans and entitlements, operator console, tenant lifecycle and billing, impersonation, shared Contact, activity timeline, notification centre, public API and webhooks, tenant export and deletion, and rate limiting.
- The former "Platform & Configuration" domain keeps the prefix **PLT** and becomes **Tenant configuration and product types**. Every item is now per tenant. PLT-01 changed from deployment-level "module toggles" to tenant **feature switches** (entitlements moved to COR-04). PLT-12, PLT-13 and PLT-14 now work on tenants and tenant templates.
- ADM-01 is now tenant back-office access. The first tenant admin is invited by provisioning (COR-05).
- **Moved**: INT-08 "Public API and webhooks" is now COR-21 and COR-22. CUS-09 "Support tickets linked to orders and courses" is now TKT-05.
- **Split**: LRN-07 is now LRN-07a "Manual enrollment" (MVP, so that a tenant without Commerce can give learners access) and LRN-07b "Bulk enrollment" (R2).
- LRN-01 no longer depends on CAT-01: a course exists without Commerce.
- New future domains: **CRM** (`CRM-01`–`CRM-09`), **TMS** (`TMS-01`–`TMS-09`) and **Ticketing** (`TKT-01`–`TKT-09`).
- The MVP adds the multi-tenant foundation and must prove two isolated tenants with different module sets on one deployment.

## How to read this catalogue

- **ID**: `<DOMAIN>-NN`. IDs may still be renumbered while this catalogue is in draft. From the first approval on, they are frozen and never reused, even for rejected features. They are not feature folder IDs: `F-NNN` IDs are assigned later by `/feature`.
- **Feature size**: each row is meant to go through one pass of the delivery workflow (requirements → architecture → development → review → QA). If the business analyst finds a row too big, it is split here into `-a` / `-b` rows.
- **Actors** (see `vision.md`):

  | Code | Actor | Code | Actor |
  |---|---|---|---|
  | OP | Platform operator (our company, in the operator console) | AC | Accountant (tenant staff) |
  | AD | Tenant admin (the client's owner or administrator) | IN | Instructor (tenant staff) |
  | ED | Content editor (tenant staff) | GU | Guest of a tenant's storefront |
  | SP | Order/support staff (tenant staff) | CU | Customer or learner of a tenant |
  | WH | Warehouse staff (tenant staff) | SR | Sales rep (tenant staff, CRM) |
  | AG | Support agent (tenant staff, Ticketing) | DS / DR | Dispatcher / driver (tenant staff, TMS) |

- **Module**: each domain belongs to a module (see "Modules and domains" below). Every feature is only visible to tenants entitled to its module.
- **MoSCoW** (for the platform as a whole): **Must** = the platform is not viable without it. **Should** = important, expected soon. **Could** = valuable, done if there is capacity. Won't-have ideas are in the parking lot.
- **Release** (proposed): **MVP**, **R2**, **R3+**, **SS** or **Later**. In the roadmap, R3+ rows marked Should are planned for **R3**, and R3+ rows marked Could, plus all rows marked Later, are planned for **Later**. **SS** (self-service) is the last planned wave, after R3, and ships only once the platform is stable (D22). Later is an unscheduled pool, not a wave that follows SS.
- **Depends on**: features that must be delivered first. "Q-n" is an open question that must be answered first. "ADR-nnnn" is an architecture decision record that must be accepted first.
- **Decision**: left empty. The product owner marks **yes**, **no** or **later**, with an optional comment.

## Modules and domains

| Module | Domains in this catalogue |
|---|---|
| Platform Core (always on) | COR; SIGN; PLT-01–PLT-08, PLT-12–PLT-14; ADM; CUS; RPT-01; INT-06 |
| Commerce: Catalog, Orders, Payments (base) | SF; CAT; ORD; PAY; PRM; PLT-09, PLT-11, PLT-15–PLT-19; RPT-02, RPT-03, RPT-05, RPT-06, RPT-08; INT-01–INT-05, INT-07 |
| Commerce: Warehouse (sub-entitlement) | INV; RPT-04 |
| Commerce: Shipping (sub-entitlement) | SHP; PLT-10; RPT-07 |
| CMS | CMS |
| Learning | LRN |
| Assessment | ASM |
| CRM (future) | CRM |
| TMS (future) | TMS |
| Ticketing (future) | TKT |

Commerce is **one module** (one bounded context, ADR-0005). Catalog, Orders and Payments are always included with it. Warehouse and Shipping are **sub-entitlements** of Commerce that a plan can include or leave out; they are not separate modules. Domain prefixes in this catalogue (CAT, ORD, PAY, INV, SHP…) are only for organising features.

The control plane (operator console, tenant registry, plans, lifecycle, billing contract, metrics and impersonation grants) is Platform Core and never depends on a business module (ADR-0007). The **house tenant** (COR-25) is an ordinary tenant that uses the business modules like any client.

## Summary

| Domain | Prefix | Module | Items | MVP | R2 | R3+ | SS | Later |
|---|---|---|---|---|---|---|---|---|
| Platform Core (SaaS) | COR | Core | 26 | 8 | 14 | 4 | 0 | 0 |
| Self-service signup | SIGN | Core | 12 | 0 | 0 | 0 | 12 | 0 |
| Tenant configuration and product types | PLT | Core / Commerce | 19 | 7 | 7 | 5 | 0 | 0 |
| Storefront | SF | Commerce | 13 | 5 | 5 | 3 | 0 | 0 |
| CMS | CMS | CMS | 10 | 2 | 3 | 5 | 0 | 0 |
| Catalog | CAT | Commerce | 12 | 3 | 6 | 3 | 0 | 0 |
| Learning (LMS) | LRN | Learning | 18 | 6 | 8 | 4 | 0 | 0 |
| Assessment | ASM | Assessment | 17 | 4 | 9 | 4 | 0 | 0 |
| Orders | ORD | Commerce | 13 | 3 | 5 | 5 | 0 | 0 |
| Customers and end-user accounts | CUS | Core | 10 | 1 | 5 | 4 | 0 | 0 |
| Payments (incl. tax and invoicing) | PAY | Commerce | 12 | 2 | 7 | 3 | 0 | 0 |
| Warehouse / Inventory | INV | Commerce | 15 | 3 | 4 | 8 | 0 | 0 |
| Shipping | SHP | Commerce | 10 | 1 | 4 | 5 | 0 | 0 |
| Promotions | PRM | Commerce | 8 | 0 | 1 | 7 | 0 | 0 |
| Reporting | RPT | Core / Commerce | 8 | 0 | 3 | 5 | 0 | 0 |
| Administration | ADM | Core | 12 | 2 | 7 | 3 | 0 | 0 |
| Integrations | INT | Commerce / Core | 7 | 0 | 1 | 6 | 0 | 0 |
| CRM (future) | CRM | CRM | 9 | 0 | 0 | 4 | 0 | 5 |
| Transport management (future) | TMS | TMS | 9 | 0 | 0 | 0 | 0 | 9 |
| Ticketing (future) | TKT | Ticketing | 9 | 0 | 0 | 6 | 0 | 3 |
| **Total** | | | **249** | **47** | **89** | **84** | **12** | **17** |

By priority: **50 Must** (all 47 MVP items, plus ADM-02, PLT-07 and COR-08 in R2), **121 Should** and **78 Could**.

By roadmap wave: **MVP 47**, **R2 89**, **R3 23** (the R3+ Should items), **SS 12** (self-service, after R3) and **Later 78** (the R3+ Could items and the rows marked Later, unscheduled).

## Decisions behind the MVP

"Decided" rows were made by the product owner and are being recorded as ADRs by the tech-architect. "Proposed" rows still need the product owner's approval.

| # | Decision | Status | Rationale |
|---|---|---|---|
| D1 | **The MVP proves the generic core with two product types**: physical (stock and shipping) and course (enrollment), with a quiz embedded in a course (assessment). Digital downloads, standalone paid tests, bundles and subscriptions come later. | Proposed | These two types are the most different from each other: one is shipped from stock, the other grants access. If checkout, orders and payments handle both in one mixed order, the fulfilment model is proven, and the other types are incremental. |
| D2 | **One online payment gateway in the MVP. No COD.** COD is PAY-03 in R2. | Proposed | Courses need instant confirmation of payment to grant access, so COD does not fit them. One gateway serves both product types. COD is still important for physical goods in Vietnam, so it comes right after the MVP. |
| D3 | **Sign-in is required at checkout.** Guest checkout (SF-09) comes later, and only for physical and digital items. | Proposed | Enrollments and test attempts belong to an account, so most course and test buyers need one anyway. |
| D4 | **Simple physical products** (one SKU each), **one default warehouse per tenant** and **one flat shipping fee** in the MVP. | Proposed | Variants, several warehouses and carrier integration do not change the generic core. Stock is still recorded as movements (INV-02), so that several warehouses can be added later. |
| D5 | **Objective, auto-graded questions only** in the MVP (single choice, multiple choice, true/false). Fill-in, essays and the manual grading queue come in R2. | Proposed | Auto-grading proves the attempt lifecycle: timer, attempt limit, pass mark and course completion. Manual grading adds a whole staff workflow (Q23). |
| D6 | **Lifetime course access only** in the MVP. Time-limited access and drip content come in R2. | Proposed | Lifetime access needs no expiry jobs or reminders. Access rules are added to an enrollment model that already exists. |
| D7 | **Only full tenant admins in the back office** in the MVP. Admins author courses and questions. Staff accounts, tenant roles and instructor workspaces come in R2. | Proposed | 1–3 people run each tenant at launch (Q10). Roles are a Must for R2. |
| D8 | **Module entitlements per plan are in the MVP** (COR-04). Commerce is one module; Warehouse and Shipping are **sub-entitlements** inside it, not separate modules (consistent with ADR-0005). Tenant-level feature switches (PLT-01) come in R2. Replaces the earlier "module toggles per deployment". | Proposed | In a multi-tenant SaaS on one codebase the plan is the switch. Retrofitting entitlement checks later means touching every feature again. |
| D9 | ~~Recommended tenancy: single-tenant per client (one deployment and one database per client).~~ **Superseded by ADR-0004.** Then: **multi-tenant, one shared deployment**, storefronts resolved by subdomain and by custom domain, and the back office, API and operator console on their own platform hosts (ADR-0004); this part still stands. ~~Data placement: pooled by default (one shared database, the tenant on every tenant-owned row, row-level security as defence in depth), with a dedicated database (silo) for an enterprise tier.~~ **Data placement superseded by D23 (ADR-0008) on 2026-12-03.** Answers Q2. | **Decided** (ADR-0004); data placement **Superseded** by D23 | Many tenants on standard plans, one codebase and one deployment to operate. The pooled data placement was replaced because the product owner prefers clear physical isolation from the start (D23). |
| D10 | **Prices are VAT-inclusive, and reviews are generic.** Reviews (CAT-11) cover any product type, including courses. | Proposed | VAT-inclusive prices are the consumer norm in Vietnam. One review system avoids building two. |
| D11 | **Modular monolith.** One Go codebase, one bounded context per module with its own database schema, and modules that talk only through public interfaces and domain events. A module is extracted into a service only when its scale, team or release cadence diverge. | **Decided** (ADR-0005) | Module boundaries are what make per-tenant entitlements and future modules (CRM, TMS, Ticketing) cheap, without the cost of microservices on day one. |
| D12 | **Hosting on Laravel Cloud first, 12-factor**, with the same application running in independently scaled roles (storefront, back office, API, per-module workers, scheduler, real-time). Kubernetes later if needed. | **Decided** (ADR-0006) | Fast start with low operations effort, without locking the platform in. |
| D13 | **The MVP proves multi-tenancy**: two tenants with different module sets (Commerce + CMS + Learning + Assessment, and Learning + Assessment only) run isolated on one deployment, and the operator creates tenants and assigns plans from the operator console on the central domain (D21). | **Decided** (product owner) | Tenancy and entitlements are the foundation every feature sits on. They cannot be proven later without rework. |
| D14 | **Tenant billing is manual and offline at the MVP.** The operator assigns plans in the console and invoices tenants outside the system. R2 introduces the Core billing contract and automates plans, subscriptions and tenant invoices through an external billing provider (COR-10, COR-11, ADR-0007). No billing code exists at the MVP. | **Decided** (product owner) | A handful of pilot tenants can be billed by hand. Automating billing before the pricing model is settled (Q29) would be wasted work. |
| D15 | **The shared Contact is in Core from the MVP** (COR-06). Customer accounts, learners and enrollments reference it. The activity timeline and the notification centre follow in R2 on the same Contact. | **Decided** (product owner) | A unified customer view is cheap to start with and expensive to retrofit once each module keeps its own "person" table. |
| D16 | **A tenant without Commerce gives learners access by manual enrollment** (LRN-07a, MVP). Selling anything requires the Commerce entitlement. | Proposed | The Learning-only MVP tenant needs some path to an enrollment. Manual enrollment matches the likely buyer (training centres and companies that collect fees outside the platform) and avoids a second, mini checkout inside Learning (Q37). |
| D17 | **Identity model (decided by the product owner on 2026-12-03, Q33; ADR-0004).** One identity store. Tenant staff and platform operators are **platform-level identities** with **memberships** in tenants, so one staff login can work for several tenants (for example an agency). Storefront customers and learners are **scoped to one tenant**: the same email with two tenants means two separate accounts and two logins. Operators have no tenant membership and enter a tenant only through impersonation (COR-13). An operator who also works in the house tenant (COR-25) has a separate staff identity there (ADR-0007). | Proposed (Q33) | The framework allows only one kind of signed-in user, so staff and end users share one identity store. Memberships fit staff who work for several clients; tenant-scoped end users match how tenants see "their" customers and keep each tenant's customer base isolated. A single customer login across tenants would need consent and a cross-tenant identity, which no pilot needs yet. |
| D18 | **Configuration, not customisation.** No per-tenant code forks. Tenant differences are plans, entitlements, settings, branding, templates and provider credentials. | Proposed | A consequence of D9 and D23: one codebase and one schema serve all tenant databases. Clients that need bespoke code are served by the public API and webhooks (COR-21, COR-22), not by forks. |
| D19 | **Ticketing is the first future module, then CRM. TMS waits for a committed design partner.** | Proposed | Ticketing sits closest to the first modules (support on orders and enrollments) and is small. CRM builds on the Contact and timeline once they exist. TMS is a different market (logistics companies) and large; building it speculatively is the biggest waste risk in the catalogue (Q38). |
| D20 | **Each tenant collects money through its own payment-provider merchant account.** The platform's own merchant account is used only to bill tenants. | Proposed | Keeps our company out of the flow of tenants' customer money (no payment-facilitator licensing) and matches how Vietnamese gateways contract (Q3, Q30). |
| D21 | **Control plane on a central domain, and a house tenant.** (1) The operator console is a Platform Core surface on the central domain (`admin.<platform-domain>`), never built on a business module, with stricter security from the MVP: operator MFA, short sessions, no "remember me", an optional IP allow-list and a platform audit (COR-03). (2) Our own business runs as the **house tenant** ("tenant zero", COR-25), an ordinary tenant on the same modules as clients: CMS for the marketing site and Learning for onboarding courses from the MVP modules, Ticketing for tenant support and CRM for leads and sales from R3. No module has a house-tenant special case. (3) Tenant billing sits behind a **Core billing contract**: manual at the MVP (D14), an external billing provider in R2 (COR-10, COR-11), and the house tenant's Commerce only once a subscription product type exists and the switch criteria of ADR-0007 hold. (4) The operator's only cross-tenant access is **aggregated, read-only metrics** (COR-26) and **audited, time-limited impersonation** (COR-13, Q35). The operator never views or edits tenant orders, payments or learners directly. | **Decided** (product owner, ADR-0007) | The control plane's levers (provision, suspend, change plan) must keep working when a module is broken. A stolen operator session must not be a key to every tenant's data, and our processor role (Q13) needs least privilege. Dogfooding the modules is cheap quality assurance, as long as it creates no special code paths. |
| D22 | **Public self-service signup and payment for clients is delivered last**, in wave **SS** after R3, once the platform is stable (entry criteria: Q42). Until then onboarding is operator-assisted (COR-05). The design leaves room for SS now through cheap extension points: one idempotent provisioning entry point (`ProvisionTenant`, COR-05), tenant lifecycle states including `pending_verification`, `pending_payment` and `trial` (COR-05, COR-08), public-facing plan fields (COR-04), reserved host names (COR-02) and the billing contract (COR-10, R2). | **Decided** (product owner, ADR-0007) | Self-service multiplies whatever is unstable: unclear pricing (Q29), billing gaps, abuse and support load. Operator-assisted onboarding of a few pilots teaches us the pricing and the onboarding path first. The extension points cost little now and avoid rework of provisioning, plans and the lifecycle later. |
| D23 | **One central database plus one database per tenant, from day one** (product owner, 2026-12-03; supersedes the data-placement part of D9 and of ADR-0004). (1) The **central database** holds the control plane: the tenant registry (including where each tenant's database lives), domains, plans, entitlements, operators, staff identities with memberships, billing, the platform audit and usage metrics. (2) Each tenant has its own **tenant database** for all of its data, including customer and learner accounts. (3) Tenant databases have **no `tenant_id`**; the application loads the right database from the central registry. (4) There is no pooled tier and no silo tier: every tenant is "siloed". **Accepted consequences**: more database connections and more operations work; a migration run per tenant database on every deploy (COR-27); a higher cost per tenant at self-service scale (Q46); and no cheap way back to pooling. | **Decided** (product owner, ADR-0008) | Clear isolation from the start, instead of isolation that depends on a filter plus row-level security. A simple mental model for the team, the AI agents and clients: "your data is your database". Per-tenant backup, restore and deletion become native database operations instead of tools we must build. Open: hosting for many databases (Q44), tenants per cluster (Q45), the SS cost guard (Q46). |

## Platform Core (SaaS) (COR)

Always on for every tenant. Tenancy, plans and entitlements, the control plane (operator console), the tenant lifecycle and the shared building blocks that every module uses. The control plane only touches the central database and never depends on a business module (D21, ADR-0007). Each tenant's data lives in its own tenant database (D23, ADR-0008).

### Tenancy, plans and operator console

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| COR-01 | Tenant model and data isolation | Every tenant's data lives in its **own tenant database**; control-plane data lives in the **central database** (D23). Every request, job, scheduled task and event runs in exactly one tenant's context, and that context connects only to the tenant's own database, found through the central registry. Work without a tenant context reaches no tenant database at all (fail closed). Resources that stay shared outside the databases (files, cache entries, search indexes, queues, broadcast channels) carry the tenant, so they never mix either. Automated cross-tenant tests become part of every feature's QA. | (system), OP | Must | MVP | ADR-0004, ADR-0005, ADR-0008 | |
| COR-02 | Tenant resolution | Each tenant's storefront and learner area is reached on its own subdomain of the platform domain. The host (or, in the back office, the selected tenant) is looked up in the central registry, which also says where the tenant's database is, and the request then works only on that database. The back office is reached on the platform's back-office address with the tenant selected, and only by users with a membership in that tenant (host layout per ADR-0004). Unknown, suspended or deleted tenants, and tenants not yet active (for example `pending_verification`), get a neutral page that reveals nothing about other tenants. **Reserved names**: the platform hosts (at least `admin`, `app`, `api`, `www`) and a maintained list of reserved words can never be a tenant subdomain; the check is shared by provisioning now and the SS subdomain picker (SIGN-05) later. | GU, CU, AD | Must | MVP | COR-01, Q28, Q33 | |
| COR-03 | Platform operator console (control plane) | The operator console on the **central domain** (`admin.<platform-domain>`), built in Platform Core and never on a business module (D21, ADR-0007). Only operator identities can sign in there; tenant staff and end users cannot, and operators cannot use it to sign in anywhere else. **Stricter security from the MVP**: MFA required at every operator sign-in, short sessions (idle and absolute time-outs), no "remember me", login throttling, an optional IP allow-list, re-authentication before dangerous actions, and a platform audit of every operator change. It never shows tenant business data (orders, payments, learners); cross-tenant access is limited to COR-26 and COR-13. MVP: one operator role. | OP | Must | MVP | COR-01, Q28, Q33, ADR-0007 | |
| COR-04 | Plans and module entitlements | The operator defines plans as sets of modules, plus the Commerce sub-entitlements Warehouse and Shipping, and assigns one plan to each tenant. Entitlements are enforced everywhere: storefront, back office, settings, product types, API, menus, jobs, reports and notifications. A module that is not entitled is invisible, not just disabled. Entitlements are control-plane data in the central database, changed only in the control plane. **Public-facing plan fields from the MVP** (extension point for SS): a public flag, a display name, a description, a price per billing period and trial days. At the MVP these fields are informational only: nothing is charged (D14), and non-public plans (for example the house tenant's internal plan) are never listed. | OP | Must | MVP | COR-03, Q37 | |
| COR-05 | Tenant registry and provisioning | The operator lists and searches tenants (name, subdomain, plan, status, created date) and creates a tenant with a name, a subdomain, a plan, an optional template and the first admin's email. **One provisioning entry point** (`ProvisionTenant`) in Core, used by the console now and by self-service signup (SIGN-07) later; it is idempotent (a repeated request never creates a second tenant or a second database), checks reserved names (COR-02), writes the tenant into the central registry, **creates the tenant's database and runs the tenant migrations on it**, records where the database lives, then lets each entitled module set up its defaults inside that database; a tenant whose database is not created and migrated yet is not reachable on any tenant host, and a retried request resumes a half-finished provisioning instead of starting again. A module that fails to set up is shown as "not ready" for that tenant without blocking the others. It invites the first tenant admin. **Lifecycle status from day one**: every tenant has a status from the full set (`pending_verification`, `pending_approval`, `pending_payment`, `trial`, `active`, `past_due`, `suspended`, `cancelled`); at the MVP the operator creates `active` or `trial` tenants and can suspend and reactivate by hand, while the other states are used by COR-08 and SS. Changing a tenant's plan changes its entitlements at once. | OP | Must | MVP | COR-02, COR-04, ADR-0007, ADR-0008 | |
| COR-27 | Tenant schema rollout | On every deploy, the tenant migrations run across **all tenant databases** (and the central migrations on the central database), so that every tenant runs the released schema. The console shows each tenant's **schema version** and the status of its last migration (up to date, pending, failed), and the operator can retry a failed tenant. **Failures are isolated**: one tenant database that fails to migrate does not stop the rollout to the others; the failed tenant is flagged and the operator is alerted. What the failed tenant's users see until it is fixed (a maintenance page or continued service on a compatible schema) and how releases stay compatible while databases are on different versions are decided in ADR-0008. MVP scope: run, show, isolate, retry. Staged rollouts (canary tenants first) are left out until the tenant count needs them. Needed from the first deploy with more than one tenant database. **Delivery**: proposed by the business analyst as story US-24 (Must) inside F-001a (tenant isolation); it is delivered with F-001 unless F-001's Q-11, decided at G1, splits it out into its own `/feature` run for this item. | OP, (system) | Must | MVP | COR-01, COR-05, ADR-0006, ADR-0008, F-001 Q-11 | |
| COR-25 | House tenant setup | Seed and configure the **house tenant** ("tenant zero"), the tenant our company runs its own business in (D21). It is an ordinary tenant, created through COR-05, flagged as the house tenant (at most one), on an internal, non-public plan with every module. It is excluded from tenant billing, from automatic lifecycle transitions and from platform revenue metrics; an operator can still suspend it by hand. It has its own tenant database and is isolated like every other tenant: our staff reach it with separate staff identities through the normal back office, never through the console. MVP uses: the marketing site on `www.<platform-domain>` (CMS) and the onboarding academy for tenant admins (Learning and Assessment). Later uses: tenant support (Ticketing, R3), leads and sales (CRM, R3) and, only after the ADR-0007 switch criteria, subscription sales (Commerce). No module code may check for the house tenant. | OP | Must | MVP | COR-05, ADM-01, ADR-0007, Q28 | |
| COR-07 | Custom domains with automatic TLS | A tenant admin adds its own domain (for example shop.client.vn), proves ownership through DNS, and gets a certificate issued and renewed automatically. The tenant picks a primary domain, and the others redirect to it. | AD, OP | Should | R2 | COR-02, Q34 | |
| COR-08 | Tenant lifecycle | Automated transitions over the status set introduced in COR-05: trial (with an end date), active, past due (a failed payment within the grace period), suspended (with a reason: the storefront shows "temporarily unavailable", the back office is read-only, the tenant database is kept intact), reactivated, and cancelled (a grace period, then a database-level export (COR-15) and deletion of the tenant database (COR-16)). From COR-10 on, billing-driven transitions react only to normalised billing events, whatever the provider; the absence of a billing signal never suspends a tenant, and the operator can always override by hand. The house tenant is exempt from automatic transitions. Every transition is logged, and the tenant admin is notified. | OP, AD | Must | R2 | COR-05, Q36, ADR-0007 | |
| COR-09 | Usage limits and quotas | Per-plan limits (for example staff seats, products, active learners, storage, emails per month), usage meters visible to the tenant and the operator, warnings before a limit, and a clear block or upgrade prompt at it. Usage is read only from the aggregated platform metrics (COR-26). | OP, AD | Should | R2 | COR-04, COR-26, Q29 | |
| COR-10 | Billing contract, SaaS plans and subscriptions | Core introduces the **billing contract** (D21): each tenant has a subscription (plan, period, status, provider reference); commands go out to the billing provider (start, change plan, cancel) and normalised events come back (subscription activated, invoice paid, payment failed, subscription cancelled), recorded once each. Plans get charged prices and billing periods from their public fields (COR-04). Upgrades and downgrades change entitlements and are prorated by a stated rule (Q29). The contract lets billing move from manual (D14) to an external provider (COR-11) and later, possibly, to the house tenant's Commerce without changing the lifecycle. | OP, AD | Should | R2 | COR-04, COR-08, Q29, ADR-0007 | |
| COR-11 | Tenant billing through an external provider, and tenant invoices | The first automated billing provider behind the billing contract (an external provider, chosen in its own ADR with Q40): recurring charges or bank transfer with automated reconciliation through the platform's own merchant account (D20), invoices to tenants (VAT e-invoices from our company if Q41 says so), billing history in the tenant back office, reminders for failed payments, and suspension after the grace period (COR-08). The house tenant is never billed. | OP, AD | Should | R2 | COR-10, COR-08, Q30, Q40, Q41, Q6 | |
| COR-12 | Operator roles | Platform roles in the operator console (for example owner/super-admin, support, billing) with their own permissions, kept apart from tenant roles. Only roles with the impersonation permission can request COR-13 grants. | OP | Should | R2 | COR-03 | |
| COR-13 | Impersonation with audit | The only way an operator sees a tenant's business data (D21, Q35). A support operator requests a grant to act as **one named back-office staff user** of one tenant (end users are never impersonated), with a recorded reason and ticket reference, a time limit, **read-only by default**, and, depending on a tenant setting, the tenant's approval (required for write access and for enterprise tenants by default). Some actions are never allowed while impersonating (credentials, MFA, API keys, payment-provider credentials, memberships, exports, tenant deletion). A banner is visible for the whole session. The start, the end and every write appear in the platform audit and in the tenant's own audit log. | OP, AD | Should | R2 | COR-12, ADM-03, Q35, ADR-0007 | |
| COR-14 | Per-tenant rate limiting and fair use | Limits per tenant on storefront and API traffic, sign-in attempts, exports, background work and its share of database connections on its cluster, so that one busy or abusive tenant cannot slow down the other tenants on the same application or database cluster. Plans can raise the limits. | (system), OP | Should | R2 | COR-01, COR-04 | |
| COR-15 | Tenant data export | A **database-level export**: a complete, consistent export of the tenant's own database plus its files, in a documented format that can also be restored into a fresh tenant database, delivered as a download when ready. Filtered CSV/Excel exports of individual records stay in ADM-12. The operator can start an export at offboarding, but it is **delivered to the tenant owner, not to the operator** (D21). | AD, OP | Should | R2 | COR-01, ADM-12, Q36 | |
| COR-16 | Tenant deletion and data erasure | A **database-level purge**: after cancellation and the grace period, the tenant's database is dropped, its files and its entries in shared stores (cache, search, queues) are deleted, and its central registry entry is closed with a deletion record kept in the central database. Usage metrics and billing records in the central database hold no personal data and are kept as the retention rules say. The purge runs as a system process for that one tenant, without giving any operator access to the data. Backups of the tenant database expire on a stated schedule. Per-contact erasure inside a live tenant stays CUS-10. | OP | Should | R2 | COR-08, COR-15, Q13, Q36 | |
| COR-26 | Aggregated platform metrics | The operator's only read path across tenants besides impersonation (D21). Each module reports aggregated usage meters per tenant and period (for example GMV in minor units, orders per day, active learners, storage, staff seats) into the central database. Aggregates only: no names, emails, addresses, order lines or payment details. A module that does not report shows zero, never another tenant's data. The control plane, quotas (COR-09) and the operator dashboard (COR-20) read only these metrics. The house tenant is excluded from platform revenue figures. | (system), OP | Should | R2 | COR-01, COR-04, ADR-0007 | |
| COR-20 | Operator dashboard | Tenants by status and plan, trials ending, usage against quotas, failed tenant payments and recurring revenue, built only from aggregated metrics (COR-26) and billing records. Later also signup funnel figures (SS). | OP | Could | R3+ | COR-09, COR-11, COR-26 | |
| COR-23 | Tenant database placement and cluster moves | Every tenant already has its own database (D23); this item lets the operator choose **where** it lives. At provisioning, the operator places the tenant's database in a chosen region or database cluster (for example a Vietnam region for a client with data-residency needs, or a dedicated cluster for an enterprise plan). Later, the operator **moves a tenant's database to another cluster** (for example a tenant that outgrows a shared cluster) with a planned, announced maintenance window, no data loss and the same code and features; the central registry is updated so that the tenant is served from the new location. Before this item, all tenant databases live on the default cluster. | OP | Should | R3+ | COR-05, COR-27, ADR-0008, Q31, Q44, Q45 | |

COR-24 "Self-service sign-up and trial" was replaced by the Self-service signup domain (SIGN-01–SIGN-12, wave SS, D22).

### Shared Contact, timeline and notifications

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| COR-06 | Shared Contact (Party) | One Contact record per person in a tenant, owned by Core. End-user accounts, customers and learners (and later CRM leads and Ticketing requesters) reference a Contact, so that every module sees the same person. MVP: Contacts are created and linked from accounts, enrollments and orders, matched by email within the tenant. Organisations come with CRM-02. | (system), AD | Must | MVP | COR-01 | |
| COR-17 | Contact de-duplication and merge | Detect likely duplicate Contacts (by email or phone) and merge them, moving accounts, orders, enrollments and timeline entries to the surviving Contact. | AD, SP | Should | R2 | COR-06 | |
| COR-18 | Activity timeline | A per-Contact timeline that every entitled module writes to through events (order placed, payment received, enrolled, quiz passed; later deal won, ticket solved, consignment delivered), shown on the contact profile. | AD, SP | Should | R2 | COR-06, CUS-03 | |
| COR-19 | Notification centre | One notification service for all modules: channels (email first), the tenant's sender identity, templates per event and language, a delivery log and end-user preferences, plus an in-app inbox for staff. ADM-04, ADM-05 and the future modules send through it. | AD, CU | Should | R2 | ADM-04, PLT-03, Q12 | |

### Public API and webhooks

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| COR-21 | Public API with per-tenant API keys | A versioned, documented API. Tenant admins create, scope and revoke API keys. The API only exposes the tenant's own data and entitled modules, under per-tenant rate limits. (Was INT-08.) | AD | Should | R3+ | COR-14, PLT-07 | |
| COR-22 | Outbound webhooks | Tenants subscribe to events (order paid, enrollment created, stock changed, contact created). Deliveries are signed and retried, with a delivery log. (Was INT-08.) | AD | Should | R3+ | COR-21 | |

## Self-service signup (SIGN)

Part of Core. Public self-service signup and payment for new clients, delivered **last**, in wave **SS** after R3, once the platform is stable (D22, entry criteria Q42). Until then every tenant is onboarded by the operator through COR-05. Every SIGN item reuses an extension point built earlier and adds no second path: plans and their public fields (COR-04), the single provisioning entry point and the lifecycle states (COR-05, COR-08), reserved names (COR-02), the billing contract (COR-10, COR-11) and the house tenant's marketing site (COR-25). "Prospect" below is a visitor who becomes the new tenant's first admin (AD).

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| SIGN-01 | Public pricing page | A pricing page on the central marketing domain lists the public plans (COR-04 public flag) with their display name, description, modules, price per period, usage limits and trial days, always in step with the plan records. Non-public plans never appear. | GU, OP | Should | SS | COR-04, COR-10, COR-25, Q29 | |
| SIGN-02 | Signup page | A prospect enters the business name, their name, email and a password, and accepts the platform terms and the data processing agreement. The signup enters the tenant registry in `pending_verification`: nothing is set up for any module and nothing is reachable on a tenant host until provisioning completes (SIGN-07). Signing up with an email that is already pending resends the verification instead of creating a duplicate. | GU | Should | SS | SIGN-01, COR-05, Q13 | |
| SIGN-03 | Email verification | The prospect confirms the email address through an expiring single-use link before anything is provisioned. Unverified signups expire and are cleaned up after a stated period. | GU | Should | SS | SIGN-02 | |
| SIGN-04 | Plan choice | A verified prospect chooses a public plan (or keeps the one picked on the pricing page) and the billing period. Plan rules (Q37) are enforced, and only public plans can be chosen. | AD | Should | SS | SIGN-03, SIGN-01, Q37 | |
| SIGN-05 | Subdomain picker | The prospect picks the tenant's subdomain with a live availability check that rejects taken names, reserved names (COR-02) and invalid formats, and suggests alternatives. The name is held for a short time while signup completes. | AD | Should | SS | SIGN-03, COR-02 | |
| SIGN-06 | Subscription checkout | The prospect pays for the chosen plan through the billing contract (COR-10) and the external billing provider (COR-11), on our company's merchant account. The tenant waits in `pending_payment` until the provider confirms; a failed or abandoned payment can be retried and never creates a second subscription. | AD | Should | SS | SIGN-04, SIGN-05, COR-10, COR-11, Q39, Q40 | |
| SIGN-07 | Automatic provisioning | When payment is confirmed or a trial starts (and approval, if on, is given), signup completes provisioning through the same `ProvisionTenant` entry point the operator uses (COR-05), with the chosen plan, subdomain and an optional template (PLT-12), and the tenant moves to `trial` or `active`. The prospect becomes the first tenant admin and lands in the back office with the onboarding checklist (PLT-13). Repeating the step never creates a second tenant. | AD, (system) | Should | SS | SIGN-05, COR-05, PLT-12, PLT-13 | |
| SIGN-08 | Trial start and conversion | A prospect can start a trial on plans with trial days (with or without a card, Q39). The tenant is in `trial` with an end date, gets reminders before the end, and converts to paid through SIGN-06; an unconverted trial moves on through the lifecycle (COR-08) and its data is kept for the grace period. One trial per business (Q39). | AD | Should | SS | SIGN-07, COR-08, COR-10, Q39 | |
| SIGN-09 | Self-service upgrade and downgrade | A tenant admin changes the plan or billing period from the back office. Upgrades take effect at once; downgrades follow the proration rule (Q29) and are refused or deferred, with a clear explanation, while usage exceeds the new plan's limits (COR-09) or the tenant uses a module the new plan lacks. | AD | Should | SS | COR-10, COR-09, COR-08 | |
| SIGN-10 | Self-service cancellation | A tenant admin cancels the subscription from the back office, with a reason and a clear statement of what happens to the data (grace period, export, deletion, Q36). Cancellation takes effect at the end of the paid period; the admin can undo it until then and is offered an export (COR-15). | AD | Should | SS | COR-08, COR-10, COR-15, Q36 | |
| SIGN-11 | Signup rate limits and CAPTCHA | Signup, verification-resend and subdomain checks are rate-limited per IP and per email, and the signup page has a CAPTCHA, so that bots cannot create tenants, send mail through the platform or reserve subdomains in bulk. Release gate for SS. | GU, OP | Should | SS | SIGN-02, COR-14, ADM-11 | |
| SIGN-12 | Manual approval switch | An operator switch in the console: when on, verified signups wait in `pending_approval` in an approval queue (with the signup details and any risk signals) until an operator approves or rejects them; when off, provisioning is automatic. Every decision is in the platform audit, and a rejected prospect gets a neutral email. Release gate for SS: SS launches with the switch on. | OP | Should | SS | SIGN-07, COR-03 | |

## Tenant configuration and product types (PLT)

Per-tenant configuration (Core), and the generic product model that Commerce and the other modules plug into.

### Tenant configuration

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PLT-01 | Tenant feature switches | Within the modules and sub-entitlements its plan grants (COR-04), a tenant admin turns optional features on or off (for example Blog, Reviews, Promotions, or Warehouse and Shipping for a tenant that only sells courses). Switched-off features disappear from the storefront, the back office, the settings and the allowed product types. | AD | Should | R2 | COR-04 | |
| PLT-02 | Tenant settings | Per tenant: business name, contact and legal information, currency, default locale, time zone, tax mode (prices with or without VAT) and, when Commerce is entitled, the order number format. Defaults are set at provisioning. | OP, AD | Must | MVP | COR-05, ADM-01, Q1 | |
| PLT-03 | Branding basics | Per tenant: logo, favicon, primary and secondary colours and fonts, applied to the tenant's storefront, learner area and emails without code changes. | OP, AD | Must | MVP | PLT-02 | |
| PLT-04 | Theme options | Configurable layout options (header style, home page layout, product card style) and a controlled custom CSS slot per tenant. | AD | Should | R2 | PLT-03 | |
| PLT-05 | Storefront localisation | Per tenant: which storefront languages are enabled and which is the default (for example Vietnamese and English), with a language switcher and locale formats for prices and dates. | AD, GU, CU | Must | MVP | PLT-02, Q7 | |
| PLT-06 | Translatable content | Edit products, categories, courses, questions and CMS content in each enabled language. | AD, ED, IN | Could | R3+ | PLT-05 | |
| PLT-07 | Roles and permissions | Predefined tenant roles (admin, content editor, order/support, warehouse, accountant, instructor) with a permission matrix enforced on every back-office action. Roles only offer permissions for entitled modules. | AD | Must | R2 | ADM-02 | |
| PLT-08 | Custom roles | Tenant admins create their own roles from the permission catalogue. | AD | Could | R3+ | PLT-07 | |
| PLT-09 | Payment method configuration | Per tenant: enable the payment providers the platform supports, enter the tenant's own merchant credentials (stored encrypted and never shown in full again), switch between sandbox and live, and choose which methods checkout offers. | AD, OP | Must | MVP | COR-04, PLT-02, Q3 | |
| PLT-10 | Shipping method configuration | Per tenant: enable shipping methods and carrier providers, with the tenant's credentials and the methods offered at checkout. | AD | Should | R2 | SHP-01 | |
| PLT-11 | Order and fulfilment rules | Per-tenant rules such as the stock reservation timeout, auto-completing digital lines, the customer cancellation window, and auto-completing an order N days after delivery. | AD | Should | R2 | ORD-02 | |
| PLT-12 | Tenant templates and demo data packs | Vertical templates (a physical shop, a course academy, a mixed store) that pre-fill a new tenant's settings and, optionally, demo data at provisioning. Also used for demos, QA and the staging tenants of the MVP proof. | OP | Must | MVP | COR-05, LRN-06, ASM-08, SF-05 | |
| PLT-13 | Tenant onboarding checklist | In the tenant back office: a checklist of setup steps (branding, settings, legal pages, payment, first product or course, test order or test enrollment), adapted to the tenant's entitled modules, with a completion score the operator can also see. | AD, OP | Should | R2 | PLT-03, PLT-09, COR-05 | |
| PLT-14 | Tenant configuration copy | Copy configuration (feature switches, settings, branding, roles) from one tenant or template to another, for example to promote a sandbox tenant's setup or to save a client's setup as a new template. | OP | Could | R3+ | PLT-07, PLT-12 | |

### Product types and fulfilment (Commerce)

Every product has a type. The type decides whether it needs shipping and stock, whether the buyer must have an account, and what happens when the order line is paid. Checkout, orders, payments and promotions are shared by all types, and one order can mix types. Only product types whose modules the tenant is entitled to are offered.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PLT-15 | Product type and fulfilment framework | Admins pick a type for each product, from the types allowed by the tenant's entitled modules. Each type declares its rules (needs shipping, needs stock, needs an account), and each order line is fulfilled and tracked by its type's fulfilment step. | AD | Must | MVP | CAT-01, COR-04 | |
| PLT-16 | Physical product type | Physical products have a weight and dimensions, are stock-tracked, require a delivery address and shipping at checkout, and are fulfilled by shipment. | AD | Must | MVP | PLT-15, INV-01 | |
| PLT-17 | Digital download type | Files are delivered as expiring, download-limited links after payment, with no shipping and no stock. | AD, CU | Should | R2 | PLT-15, PAY-02 | |
| PLT-18 | Bundles | Sell several products, which can be of different types (for example a book plus a course), as one product at a bundle price. Each component is fulfilled by its own type. | AD, CU | Should | R3+ | PLT-15, PLT-17 | |
| PLT-19 | Subscriptions and memberships | Recurring plans that give a tenant's customers access to a set of courses or tests, or member pricing, with renewal, cancellation and failed-payment handling. (Not to be confused with the tenant's own SaaS subscription, COR-10.) | CU, AD | Could | R3+ | PLT-15, PAY-02, LRN-08 | |

The course type is delivered by **LRN-05**, and the test/exam type by **ASM-13**.

## Storefront (SF)

Part of Commerce. Each tenant's storefront is served on the tenant's own domain.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| SF-01 | Home page | A landing page with category entry points, newest products and courses, and store information. CMS banners and sections plug in later. | GU, CU | Must | MVP | SF-02 | |
| SF-02 | Category and product listing | Paginated lists of published products of all enabled types, per category and for the whole store, sortable by newest and by price. | GU, CU | Must | MVP | CAT-01, CAT-02 | |
| SF-03 | Product detail page | Images, description, price and add-to-cart, with type-specific sections: availability for physical items; curriculum, instructor and what is included for courses. | GU, CU | Must | MVP | CAT-03, PLT-16, LRN-01 | |
| SF-04 | Shopping cart | A cart that mixes product types, with a live subtotal at current prices and quantities limited by stock for physical items. Courses can only be added once, and a course the customer already owns cannot be added. A guest's cart survives sign-in. | GU, CU | Must | MVP | SF-03, CUS-01 | |
| SF-05 | Checkout and order placement | A signed-in customer reviews the cart. A delivery address and the shipping fee are only asked for when the cart has physical items. Placing the order locks prices, reserves stock, never creates duplicates, and hands over to payment. | CU | Must | MVP | SF-04, SHP-01, INV-03 | |
| SF-06 | Keyword search | Search across products, courses and tests. Vietnamese queries match with or without diacritics. | GU, CU | Should | R2 | SF-02 | |
| SF-07 | Faceted filters | Filter by product type, price range, availability, brand, course level and attributes, with result counts. | GU, CU | Should | R2 | SF-06, CAT-05 | |
| SF-08 | Cart merge on sign-in | Merge a guest cart into a saved customer cart under clear rules for duplicate lines, owned courses and stock limits. | CU | Should | R2 | SF-04 | |
| SF-09 | Guest checkout | Guests order physical and digital items with an email and a phone number. Courses and tests still require an account. | GU | Should | R2 | SF-05, PAY-03, Q8 | |
| SF-10 | Guest order lookup | Look up an order's status with the order number and phone or email. | GU | Should | R2 | SF-09 | |
| SF-11 | Wishlist | Save products and courses to a wishlist and move them to the cart. | CU | Could | R3+ | CUS-01 | |
| SF-12 | Related and recommended products | "Related" and "frequently bought together" blocks on product, course and cart pages. | GU, CU | Could | R3+ | CAT-10 | |
| SF-13 | Back-in-stock alerts | Subscribe to an out-of-stock physical product and get an email when it is available again. | GU, CU | Could | R3+ | INV-01, ADM-05 | |

## CMS (CMS)

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| CMS-01 | Static content pages | Create and publish rich-text pages (about, terms, privacy, refund and returns policy, shipping policy), linked from the storefront. | ED, AD | Must | MVP | ADM-01 | |
| CMS-02 | Banners | Home page banners and sliders with a link, display order, start/end schedule and separate desktop/mobile images. | ED | Should | R2 | SF-01 | |
| CMS-03 | Navigation menus | Editable header and footer menus that link to categories, pages, courses, collections or URLs. | ED | Must | MVP | CMS-01, CAT-02 | |
| CMS-04 | Home page featured sections | Arrange curated sections (featured courses, new arrivals, a collection) on the home page. | ED | Should | R3+ | CMS-02, CAT-08 | |
| CMS-05 | SEO metadata | Editable slug, meta title, meta description and social image for products, courses, categories and pages, with canonical URLs (on the tenant's primary domain) and structured data (Product, Course). | ED | Should | R2 | CAT-01, CMS-01 | |
| CMS-06 | XML sitemap and robots | An automatically generated sitemap per tenant domain that updates when content is published, and a configurable robots file. | ED | Should | R2 | CMS-05 | |
| CMS-07 | URL redirects | Manage permanent redirects, and create one automatically when a slug changes. | ED | Could | R3+ | CMS-05 | |
| CMS-08 | Media library | A shared library to upload, browse, reuse and add alt text to content images. | ED | Could | R3+ | ADM-01 | |
| CMS-09 | Blog | Posts with categories, authors and scheduled publishing, and storefront blog pages. | ED, GU | Could | R3+ | CMS-05, CMS-08 | |
| CMS-10 | Landing page builder | Compose campaign pages from reusable blocks (banner, product or course grid, text, countdown). | ED | Could | R3+ | CMS-02, CMS-04 | |

## Catalog (CAT)

Part of Commerce. Shared by all product types. Type-specific details live in PLT, LRN and ASM.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| CAT-01 | Product management | Create, edit, publish, unpublish and archive products with a name, description, SKU and price (in the tenant currency, in minor units). Drafts stay hidden. | AD | Must | MVP | ADM-01, PLT-02 | |
| CAT-02 | Category management | A nested category tree with display order. Products of any type can be assigned to one or more categories. | AD | Must | MVP | CAT-01 | |
| CAT-03 | Product images | Upload several images per product, reorder them, choose the main image and add alt text. | AD | Must | MVP | CAT-01 | |
| CAT-04 | Product variants | Options such as size and colour on physical products, generating SKUs with their own price, stock and image. | AD, CU | Should | R2 | PLT-16, INV-02, Q9 | |
| CAT-05 | Attributes and specifications | Typed attributes grouped in attribute sets, shown on the product page and used by filters. | AD | Should | R2 | CAT-01 | |
| CAT-06 | Brands | Brand records with a logo, a brand page and a brand filter. | AD, ED | Could | R3+ | SF-07 | |
| CAT-07 | Sale price and price scheduling | A compare-at price and a scheduled sale price with a start and end time, for any product type. | AD | Should | R2 | CAT-01 | |
| CAT-08 | Collections | Manual or rule-based groupings (for example "New arrivals" or "Exam prep") used in menus and on the home page. | AD, ED | Should | R3+ | CAT-01 | |
| CAT-09 | Product import and export | Bulk create and update products, prices and stock from CSV/Excel, with a validation report, and export in the same format. | AD | Should | R2 | CAT-01, INV-02 | |
| CAT-10 | Related, cross-sell and upsell links | Manually link products to each other as related items, cross-sells or upsells. | AD | Could | R3+ | CAT-01 | |
| CAT-11 | Reviews and ratings | Verified buyers and enrolled learners rate and review a product, course or test. The average rating appears on the detail page. | CU, GU | Should | R2 | ORD-02, LRN-06 | |
| CAT-12 | Review moderation | Staff approve, reject or reply to reviews, and handle reviews reported as abusive. | SP, ED, IN | Should | R2 | CAT-11, PLT-07 | |

## Learning (LRN)

Online courses: structure, content, enrollment, access, progress and certificates. Learning works without Commerce: courses exist on their own, and learners are enrolled by staff. When Commerce is also entitled, a course becomes sellable through the course product type (LRN-05). Course reviews are covered by CAT-11.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| LRN-01 | Course builder | Create courses with ordered modules and lessons, an instructor name and bio, a cover image, a level and an estimated duration, with a draft or published state. A course does not need a product. | AD | Must | MVP | ADM-01, COR-04 | |
| LRN-02 | Text and file lessons | Rich-text lessons and downloadable attachments, available only to enrolled learners. | AD, CU | Must | MVP | LRN-01 | |
| LRN-03 | Video lessons | Video lessons that play only for enrolled learners, through the chosen video hosting, with no public video URLs. | AD, CU | Must | MVP | LRN-01, Q21 | |
| LRN-04 | Live session lessons | A scheduled session with a date, time and meeting link, shown to enrolled learners, with a reminder before it starts and an optional recording afterwards. | AD, IN, CU | Should | R2 | LRN-01, ADM-05 | |
| LRN-05 | Course purchase and enrollment | The course product type (needs Commerce). When a course line is paid, exactly one enrollment is created and the learner gets an access email. A refund revokes the access. | CU, AD | Must | MVP | PLT-15, LRN-01, PAY-02 | |
| LRN-06 | My courses and course player | The learner's course list, lesson navigation, marking lessons complete, resuming, and the progress percentage. A course is complete when all required lessons are done and any required quiz is passed. Works the same whether the enrollment came from an order or from staff. | CU | Must | MVP | LRN-02, LRN-05 or LRN-07a | |
| LRN-07a | Manual enrollment | Staff enroll a learner in a course by email. A new learner gets an invitation to create an account; an existing learner gets an access email. Staff can unenroll with a recorded reason. This is how learners get access when the tenant has no Commerce (D16). | AD, SP | Must | MVP | LRN-01, CUS-01 | |
| LRN-07b | Bulk enrollment | Enroll or unenroll learners from a CSV file (for example a company cohort or complimentary access), with a validation report and a recorded reason. | AD, SP | Should | R2 | LRN-07a | |
| LRN-08 | Time-limited access | Courses grant either lifetime access or access for N days. Learners get expiry reminders, and staff can extend access. | AD, CU | Should | R2 | LRN-05 | |
| LRN-09 | Drip content | Unlock lessons or modules by days since enrollment, on a fixed date, or after the previous lesson is completed. | AD, CU | Should | R2 | LRN-06 | |
| LRN-10 | Free preview lessons | Mark lessons as free previews that guests can watch from the course page. | AD, GU | Should | R2 | LRN-06 | |
| LRN-11 | Instructor profiles and workspace | Instructor accounts with a public profile. Instructors author their own courses and see their own learners, questions and grading. | IN, AD | Should | R2 | LRN-01, PLT-07 | |
| LRN-12 | Learner progress reports | Staff see progress and completion per course and per learner, with an export. | AD, IN | Should | R2 | LRN-06 | |
| LRN-13 | Certificates | Branded PDF certificates issued on course completion or on passing an exam, each with a unique public verification link on the tenant's domain. | CU, AD | Should | R2 | LRN-06, PLT-03, Q22 | |
| LRN-14 | Course Q&A | Learners ask questions on a lesson. Instructors and staff answer them, and the learner is notified. | CU, IN | Could | R3+ | LRN-11 | |
| LRN-15 | Corporate seats | A company buys N seats for a course, assigns learners to them, and sees seat usage and progress. | CU, AD | Could | R3+ | LRN-07b, CUS-06, Q17 | |
| LRN-16 | Learning paths | An ordered series of courses (and exams), with overall progress and a path certificate. | AD, CU | Could | R3+ | LRN-13 | |
| LRN-17 | SCORM/xAPI package import | Import standard e-learning packages as lessons and track their completion. | AD | Could | R3+ | LRN-06 | |

## Assessment (ASM)

Question banks, quizzes and exams, either embedded in courses or sold on their own (with Commerce).

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| ASM-01 | Question bank (objective types) | Single-choice, multiple-choice and true/false questions with an explanation, categories, tags and difficulty, searchable in the back office. | AD | Must | MVP | ADM-01, COR-04 | |
| ASM-02 | Fill-in-the-blank questions | Questions with one or more accepted answers and matching rules (case, diacritics, spaces). | AD | Should | R2 | ASM-01 | |
| ASM-03 | Essay questions | Free-text (and optional file upload) answers that are scored manually against a rubric. | AD, IN | Should | R2 | ASM-01, Q23 | |
| ASM-04 | Rich media in questions | Images and audio (for example listening tests) in questions and answer options. | AD | Should | R2 | ASM-01 | |
| ASM-05 | Question import and export | Bulk import and export questions with an Excel template, with a validation report. | AD | Should | R2 | ASM-01 | |
| ASM-06 | Quiz and exam builder | Assemble a quiz from selected questions, with a time limit, an attempt limit, a pass mark, shuffling of questions and options, and settings for when results and answers are shown. | AD | Must | MVP | ASM-01 | |
| ASM-07 | Quizzes in courses | Place a quiz as a lesson in a course module, and optionally require passing it for course completion. | AD | Must | MVP | ASM-06, LRN-01 | |
| ASM-08 | Attempts and auto-grading | Learners start, answer, autosave and submit attempts. The timer runs on the server and auto-submits at expiry. There is only one active attempt per learner, attempt limits are enforced, and correct answers never reach the browser before submission. Objective answers are graded at once, with pass or fail. | CU | Must | MVP | ASM-07, LRN-06 | |
| ASM-09 | Random draw from the bank | Draw rules by category, tag and difficulty, so that each attempt gets its own question set. | AD | Should | R2 | ASM-06 | |
| ASM-10 | Manual grading queue | A queue of attempts waiting for grading, with rubric scoring, feedback and result release. The final score is recalculated. | IN, AD | Should | R2 | ASM-03, PLT-07 | |
| ASM-11 | My results and attempt review | Learners see their attempt history, scores and pass/fail, and review their answers within the visibility settings. | CU | Should | R2 | ASM-08 | |
| ASM-12 | Results and analytics | Pass rate, score distribution, and per-question difficulty and answer breakdown for each quiz or exam, with an export. | AD, IN | Should | R2 | ASM-08 | |
| ASM-13 | Standalone paid tests | The test/exam product type (needs Commerce). Buying it grants N attempts within a validity period, from its own landing page. Extra attempts can be bought. | CU, AD | Should | R2 | PLT-15, ASM-08, PAY-02 | |
| ASM-14 | Exam windows and scheduled sessions | Exams that open and close at set times, or scheduled sessions that all candidates start together. | AD, CU | Should | R3+ | ASM-13 | |
| ASM-15 | Sections and weighted scoring | Multi-section exams with their own time and score per section, question weights and optional negative marking. | AD | Could | R3+ | ASM-06 | |
| ASM-16 | Practice mode | Untimed attempts with instant per-question feedback that do not count toward the official result. | CU | Could | R3+ | ASM-08 | |
| ASM-17 | Advanced integrity and proctoring | Tab-switch and focus-loss logging, a full-screen requirement, a device or IP lock, and optional webcam proctoring through a provider. | AD, CU | Could | R3+ | ASM-08, Q24 | |

## Orders (ORD)

Part of Commerce.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| ORD-01 | Back-office order list and detail | Orders filterable by status, date, payment status and product type, and an order page with the lines, customer, address, totals and payment. | SP, AD | Must | MVP | SF-05 | |
| ORD-02 | Order and line status workflow | The order status is derived from each line's fulfilment status (shipment for physical items, enrollment for courses), with only allowed transitions and a status history. Cancelling releases or returns the stock and revokes access exactly once. | SP, AD | Must | MVP | ORD-01, INV-02, PLT-15 | |
| ORD-03 | My orders | Customers see their orders with locked prices, totals and per-line status, with links to their courses. | CU | Must | MVP | SF-05 | |
| ORD-04 | Order timeline and internal notes | A chronological log of status, payment, shipment and enrollment events, plus internal staff comments. | SP | Should | R2 | ORD-02 | |
| ORD-05 | Manual order creation | Staff create orders for customers who order by phone or chat (Facebook, Zalo), using the same pricing, stock and fulfilment rules. | SP | Should | R2 | ORD-02, CUS-03 | |
| ORD-06 | Customer self-cancellation | Customers cancel an order before it is confirmed or shipped, within the configured window. | CU | Should | R3+ | ORD-02, PLT-11 | |
| ORD-07 | Order editing before fulfilment | Staff change items, quantities or the address of an unfulfilled order. Totals, stock and payment are reconciled. | SP | Could | R3+ | ORD-04 | |
| ORD-08 | Return requests (RMA) | Customers request returns of delivered physical items within the return window, with a reason and photos. Staff approve or reject them. | CU, SP | Should | R2 | ORD-02, Q11 | |
| ORD-09 | Return receipt and restock | Warehouse staff receive and inspect returns, then restock or write off the items, which triggers the refund. | WH, SP | Should | R2 | ORD-08, PAY-06 | |
| ORD-10 | Exchanges | Replace a returned item with another size, colour or product, without a refund and a new order. | CU, SP | Could | R3+ | ORD-09, CAT-04 | |
| ORD-11 | Buy again | Add all the physical items of a past order back to the cart. | CU | Could | R3+ | ORD-03 | |
| ORD-12 | COD risk controls | Record order verification calls, flag phone numbers with refused deliveries, and hold risky COD orders before shipping. | SP | Should | R2 | PAY-03, ORD-04 | |
| ORD-13 | Partial shipments and order splitting | Ship physical lines in several parcels or from several warehouses, and track each part. | WH, SP | Could | R3+ | INV-09, SHP-04 | |

## Customers and end-user accounts (CUS)

Part of Core. End-user accounts and contact profiles are used by every module (a Learning-only tenant's learners have accounts too). Every account is linked to a shared Contact (COR-06). Commerce-specific items (CUS-02, CUS-06) only appear when Commerce is entitled.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| CUS-01 | End-user accounts | Register (if the tenant allows self-registration), accept an invitation, sign in, sign out, reset the password and edit the profile (name, email, phone) on the tenant's storefront or learner area, in the enabled languages. End-user accounts are scoped to one tenant (D17), and each is linked to a Contact. | GU, CU | Must | MVP | COR-06, PLT-05, Q33 | |
| CUS-02 | Address book | Save several delivery addresses with a default, and pick one at checkout. | CU | Should | R2 | SHP-02 | |
| CUS-03 | Back-office contact list and profile | Search contacts and see their profile, orders, enrollments, test results, addresses and internal notes, showing only the entitled modules. | SP, AD | Should | R2 | PLT-07, COR-06 | |
| CUS-04 | Block or deactivate end users | Stop an end user from signing in, ordering and learning, with a recorded reason, and reverse it. | SP, AD | Should | R2 | CUS-03 | |
| CUS-05 | Customer segments | Rule-based segments (spend, last order, owned courses, province) used for targeting and reports. CRM-05 later extends segments to every module. | AD | Could | R3+ | CUS-03 | |
| CUS-06 | Business (B2B) accounts | Company accounts with a tax code and several members, group price lists and invoice details by default. Shares the organisation record with CRM-02. | CU, AD, AC | Could | R3+ | CUS-03, PAY-11, Q17 | |
| CUS-07 | Social login | Sign in with Google, Facebook or Zalo, per tenant. | GU, CU | Could | R3+ | CUS-01 | |
| CUS-08 | Contact form and support inbox | A storefront contact form whose messages land in a back-office inbox with an assignee and a status. When Ticketing is entitled, messages become tickets instead (TKT-04). | GU, CU, SP | Should | R2 | PLT-07, CMS-01 | |
| CUS-10 | Personal data rights | End users download their data and request account deletion. Staff process the request with anonymisation where records must be kept. The tenant is the data controller (Q13). | CU, AD | Should | R2 | CUS-01, Q13 | |
| CUS-11 | Marketing consent and newsletter sign-up | Opt in or out of marketing at registration, in the account and in the footer, with a consent record on the Contact. | GU, CU | Could | R3+ | CUS-01, ADM-10 | |

CUS-09 "Support tickets linked to orders and courses" moved to Ticketing as TKT-05.

## Payments (PAY)

Part of Commerce. Payment methods, refunds and reconciliation for the money a tenant collects from its own customers, through the tenant's own merchant accounts (D20). This domain also covers tax and invoicing. Billing of tenants by our company is COR-10 and COR-11.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PAY-01 | Payment records and status | Each order has payment records (provider, method, amount, status). Paid, unpaid and failed payments are visible to staff and drive order fulfilment. | SP, AC | Must | MVP | SF-05 | |
| PAY-02 | Online payment gateway (first provider) | Pay at checkout through the gateway configured for the tenant (cards, QR, e-wallet). The payment is confirmed by verified webhook, routed to the right tenant, failed and abandoned payments are handled, and replays never confirm twice. | CU | Must | MVP | PAY-01, PLT-09, Q3 | |
| PAY-03 | Cash on delivery | COD for orders that contain only physical items, with staff marking the cash as collected. | CU, SP | Should | R2 | PAY-01, PLT-16, Q4 | |
| PAY-04 | Bank transfer with VietQR | Show a VietQR code with the order reference. Staff confirm receipt, or a bank feed confirms it later. | CU, AC | Should | R2 | PAY-01 | |
| PAY-05 | Second payment provider | Add a second gateway or e-wallet as another provider that tenants can enable. | OP, CU | Could | R3+ | PAY-02 | |
| PAY-06 | Refunds | Full and partial refunds, through the gateway or recorded manually (COD, bank transfer), linked to cancellations, returns and access revocation. | SP, AC | Should | R2 | PAY-02 | |
| PAY-07 | Payment transaction log | Every payment attempt, webhook event and status change, for investigation. | AC, SP | Should | R2 | PAY-02 | |
| PAY-08 | Gateway settlement reconciliation | Import settlement reports, match them to payments and refunds, and flag mismatches. | AC | Could | R3+ | PAY-07 | |
| PAY-09 | COD remittance reconciliation | Match the carrier's COD payouts to delivered orders, and track outstanding COD per carrier. | AC | Should | R3+ | PAY-03, SHP-05 | |
| PAY-10 | Tax configuration | VAT rates per tax class (physical goods and education services may differ), VAT-inclusive or VAT-exclusive pricing, and the VAT breakdown on orders. | AC, AD | Should | R2 | PLT-02, Q6 | |
| PAY-11 | Company invoice request at checkout | Customers request a VAT invoice by giving the company name, tax code, address and invoice email. | CU | Should | R2 | SF-05 | |
| PAY-12 | VAT e-invoice issuance | Issue, cancel and adjust e-invoices through the tenant's chosen provider when an order is paid or delivered. | AC | Should | R2 | PAY-10, PAY-11, Q6 | |

## Warehouse / Inventory (INV)

Part of Commerce, behind the Warehouse sub-entitlement. Applies only to physical items.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| INV-01 | Stock levels | On-hand, reserved and available quantity per SKU in a single default warehouse, with storefront availability. | AD, WH | Must | MVP | CAT-01 | |
| INV-02 | Stock adjustments and movement history | Manual adjustments with a reason. Every stock change (reservation, sale, cancellation, adjustment) is recorded as a movement that can be audited. | WH, AD | Must | MVP | INV-01 | |
| INV-03 | Stock reservation with expiry | Placing an order reserves stock. The reservation becomes a sale when the payment is confirmed, and is released when the payment fails or expires, or the order is cancelled. | (system), SP | Must | MVP | INV-02 | |
| INV-04 | Multiple warehouses | Create warehouses, keep stock per warehouse, and aggregate availability for the storefront. | AD, WH | Should | R3+ | INV-02, Q16 | |
| INV-05 | Low-stock alerts and reorder points | A threshold per SKU, a low-stock list and an alert to warehouse staff. | WH | Should | R2 | INV-01 | |
| INV-06 | Goods receiving | Record inbound receipts (supplier, quantities, unit cost) that increase stock through movements. | WH | Should | R2 | INV-02 | |
| INV-07 | Suppliers and purchase orders | Supplier records and purchase orders, received fully or partially. | WH, AC | Could | R3+ | INV-06 | |
| INV-08 | Stock transfers | Move stock between warehouses with an in-transit state. | WH | Should | R3+ | INV-04 | |
| INV-09 | Order allocation rules | Choose the fulfilling warehouse by priority, stock or proximity, with a manual override. | SP, WH | Should | R3+ | INV-04 | |
| INV-10 | Pick lists | Pick lists that batch the confirmed physical lines. | WH | Should | R2 | ORD-02 | |
| INV-11 | Packing and hand-over | Verify the picked items, record weight and dimensions, print a packing slip, and mark the hand-over to the carrier. | WH | Should | R2 | INV-10 | |
| INV-12 | Stocktake | Count sessions, variance review, and posting of the approved adjustments. | WH, AD | Could | R3+ | INV-02 | |
| INV-13 | Barcode support | SKU barcodes, label printing, and scanning in receiving, picking and packing. | WH | Could | R3+ | INV-06, INV-11 | |
| INV-14 | Batch, lot and expiry tracking | Track stock by lot and expiry date, and pick the earliest-expiring stock first. | WH | Could | R3+ | INV-06, Q9 | |
| INV-15 | Inventory cost and valuation | Weighted average cost per SKU from receipts, and the stock value at any date. | AC | Could | R3+ | INV-06 | |

## Shipping (SHP)

Part of Commerce, behind the Shipping sub-entitlement. Applies only to physical items. Carriers are providers, so a tenant's own fleet managed in TMS can later act as a carrier (TMS-09).

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| SHP-01 | Flat shipping fee | One tenant-wide fee with an optional free-shipping threshold, applied when the cart contains physical items. | AD | Must | MVP | PLT-02, Q5 | |
| SHP-02 | Structured Vietnamese addresses | Province and ward selection on the current administrative units, with phone validation. | CU, SP | Should | R2 | SF-05, Q14 | |
| SHP-03 | Shipping zones and rates | Fees by province or zone and by weight band, with a free-shipping threshold per zone. | AD | Should | R2 | SHP-02 | |
| SHP-04 | Carrier integration (first carrier) | Create a shipment with the chosen carrier from an order, using the tenant's carrier account, get the tracking number and label, and pass on any COD amount. | WH, SP | Should | R2 | INV-11, SHP-02, PLT-10, Q5 | |
| SHP-05 | Shipment tracking | Carrier status updates change the shipment and line status, and customers get a tracking link. | CU, SP | Should | R2 | SHP-04 | |
| SHP-06 | Failed delivery and return-to-sender | Handle failed attempts and refused parcels, and restock returned parcels. | SP, WH | Should | R3+ | SHP-05 | |
| SHP-07 | Live carrier rates at checkout | Quote the shipping fee from the carrier's rate API. | CU | Could | R3+ | SHP-04 | |
| SHP-08 | Multiple shipping methods | Standard, express or same-day options with their own fees and delivery estimates. | CU, AD | Could | R3+ | SHP-03 | |
| SHP-09 | Second carrier and carrier selection | Add a second carrier, and choose a carrier per order by rule or manually. | SP, AD | Could | R3+ | SHP-04 | |
| SHP-10 | Store pickup | Collect the order at a store or warehouse, with a pickup code. | CU, WH | Could | R3+ | INV-04 | |

## Promotions (PRM)

Part of Commerce. Shared across all product types.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| PRM-01 | Coupon codes | Percentage or fixed codes with a minimum order, validity dates, usage limits, and an optional restriction to product types, categories or products. | CU, AD | Should | R2 | SF-05 | |
| PRM-02 | Automatic cart promotions | Rule-based discounts without a code (spend X and get Y off, buy X and get Y, free gift). | CU, AD | Could | R3+ | PRM-01 | |
| PRM-03 | Shipping promotions | Free or discounted shipping by code or by rule. | CU, AD | Could | R3+ | PRM-01, SHP-03 | |
| PRM-04 | Flash sales | Time-boxed sale prices with quantity caps and a countdown. | CU, AD | Could | R3+ | CAT-07 | |
| PRM-05 | Targeted promotions and code batches | Restrict promotions to customer segments, and generate batches of single-use codes. | AD | Could | R3+ | PRM-01, CUS-05 | |
| PRM-06 | Gift cards and store credit | Sell and redeem gift cards, and issue store credit, usable at checkout. | CU, SP | Could | R3+ | PAY-01 | |
| PRM-07 | Loyalty points | Earn points on fulfilled orders and redeem them at checkout. | CU | Could | R3+ | ORD-02 | |
| PRM-08 | Abandoned cart reminders | Remind consenting signed-in customers about carts they left, optionally with a coupon. | CU | Could | R3+ | ADM-05, CUS-11 | |

## Reporting (RPT)

Per tenant. Learning and assessment reports are LRN-12 and ASM-12. Operator-level reporting across tenants is COR-20, built only from aggregated metrics (COR-26).

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| RPT-01 | Back-office dashboard | Today's orders and revenue, orders waiting for fulfilment, new enrollments, grading backlog and low stock. Widgets follow the tenant's entitled modules. | AD, SP | Should | R2 | ORD-02, COR-04 | |
| RPT-02 | Sales report | Revenue, orders and average order value by period, product, product type and category, with export. | AD, AC | Should | R2 | ORD-02 | |
| RPT-03 | Payments and refunds report | Amounts collected by method, refunds and outstanding amounts, for the accounting close. | AC | Should | R2 | PAY-06 | |
| RPT-04 | Inventory report | Stock on hand and its value, movements per period, and slow-moving SKUs. | WH, AC | Could | R3+ | INV-15 | |
| RPT-05 | Customer report | New and returning customers, repeat purchase rate, and top customers. | AD | Could | R3+ | CUS-03 | |
| RPT-06 | Promotion performance | Usage, discount cost and attributed revenue per promotion. | AD | Could | R3+ | PRM-01 | |
| RPT-07 | Fulfilment and delivery report | Time to ship, delivery time, and failed or refused COD rates by carrier and province. | AD, SP | Could | R3+ | SHP-05 | |
| RPT-08 | Tax report | VAT output per period and the list of issued e-invoices. | AC | Could | R3+ | PAY-12 | |

## Administration (ADM)

Part of Core. Tenant back-office access, staff, notifications, compliance and data export.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| ADM-01 | Tenant back-office access | A protected back office for each tenant, on the platform's back-office address (ADR-0004). The first tenant admin is invited at provisioning (COR-05), sets a password and gets a membership in the tenant. A user with memberships in several tenants picks the tenant; a user can never reach a tenant without a membership, nor the operator console. | AD | Must | MVP | COR-02, COR-05, Q33 | |
| ADM-02 | Staff accounts | Invite staff to the tenant (creating or reusing their platform-level identity), and deactivate or reactivate their membership. Staff are kept separate from end-user accounts. Counts against the plan's staff seats (COR-09). | AD | Must | R2 | ADM-01 | |
| ADM-03 | Audit log | Who changed what and when, for products, prices, courses, questions, grades, orders, stock, payments, settings and staff. Operator actions on the tenant, including impersonation, appear in the tenant's log. | AD | Should | R2 | ADM-02 | |
| ADM-04 | Order confirmation and access email | Exactly one email per paid order, in the customer's language, from the tenant's sender identity, with the order summary and links to any purchased courses. | CU | Must | MVP | PAY-02, LRN-05 | |
| ADM-05 | Lifecycle emails | Emails for shipped, delivered and cancelled orders, refunds, return decisions, access expiry, live-session reminders and graded results, sent through the notification centre. | CU | Should | R2 | ADM-04, COR-19 | |
| ADM-06 | SMS and Zalo notifications | Key notifications by SMS or Zalo (ZNS) as well as by email, as channels of the notification centre. | CU | Could | R3+ | ADM-05, Q12 | |
| ADM-07 | Notification templates | Edit the subject and body of each notification per event and language, with branding and a preview. | ED, AD | Could | R3+ | ADM-05, PLT-03 | |
| ADM-08 | Staff alerts | Alert staff about new orders, low stock, failed payments, returns and grading backlog. | SP, WH, IN | Could | R3+ | PLT-07 | |
| ADM-09 | Staff two-factor authentication | Require a second factor for tenant back-office sign-in, which a tenant admin can enforce per role. Operator MFA is not part of this item: it is required from the MVP in the console (COR-03, D21). | AD | Should | R2 | ADM-02, COR-03 | |
| ADM-10 | Cookie consent and terms acceptance | A cookie consent banner with a consent record, and acceptance of the terms at checkout. | GU, CU | Should | R2 | CMS-01 | |
| ADM-11 | Bot and abuse protection | Protect registration, sign-in, checkout, contact forms and test attempts against bots and brute force. | GU, CU | Should | R2 | CUS-01 | |
| ADM-12 | Export centre | Filtered CSV/Excel exports of orders, customers, enrollments, results, stock and payments, delivered as downloads when ready. | AD, AC | Should | R2 | PLT-07 | |

## Integrations (INT)

Payment, carrier, e-invoice and video providers are covered in their own domains (PAY-02, SHP-04, PAY-12, LRN-03). The public API and webhooks (formerly INT-08) are now COR-21 and COR-22.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| INT-01 | Analytics and ad pixels | GA4, Meta and TikTok pixels with e-commerce events, configured per tenant and gated by cookie consent. | AD | Should | R2 | ADM-10 | |
| INT-02 | Product feeds | Product feeds for Google Merchant Center and the Facebook/TikTok catalogues. | AD | Could | R3+ | CMS-05 | |
| INT-03 | Marketplace product and stock sync | Publish physical products to the first marketplace (Shopee, Lazada or TikTok Shop) and keep its stock in sync. | AD, WH | Could | R3+ | INV-02, Q18 | |
| INT-04 | Marketplace order import | Import marketplace orders so that they are fulfilled and counted in stock. | SP, WH | Could | R3+ | INT-03, ORD-05 | |
| INT-05 | Accounting software export | Export sales, payments, invoices and stock values to the chosen accounting software (for example MISA). | AC | Could | R3+ | PAY-12, Q19 | |
| INT-06 | Chat widgets | Messenger, Zalo OA or live-chat widget on the storefront. | GU, CU, SP | Could | R3+ | PLT-01 | |
| INT-07 | Email marketing sync | Sync consenting customers and their segments to an email marketing platform. Tenants with CRM may use CRM-06 instead. | AD | Could | R3+ | CUS-11, CUS-05 | |

## CRM (CRM), future module

Leads, organisations, deals and activities on top of the shared Contact (COR-06) and activity timeline (COR-18). Proposed as the second future module, after Ticketing (D19).

**Integrates with**: Core Contact and timeline (every CRM record is about a Contact); Customers (CUS-05 segments, CUS-06 B2B accounts, CUS-11 consent); Orders (ORD-05 manual orders, from a won deal); Learning (LRN-15 corporate seats); Promotions (PRM-05 targeted promotions); Integrations (CRM-06 can replace INT-07 for CRM tenants).

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| CRM-01 | Leads | Capture leads manually, by import or from forms, as Contacts with a source, an owner and a status. Qualify, disqualify or convert them. | SR, AD | Should | R3+ | COR-06, PLT-07 | |
| CRM-02 | Organisations and relationships | Companies as Parties, with people linked to them by role. Shared with B2B accounts (CUS-06). | SR | Should | R3+ | COR-06 | |
| CRM-03 | Deals pipeline | Configurable pipelines and stages, deal value in minor units, expected close date, owner, a board view, and won and lost reasons. | SR, AD | Should | R3+ | CRM-01 | |
| CRM-04 | Activities and tasks | Log calls, meetings and notes, and schedule tasks with due dates and reminders, on contacts and deals. Everything appears on the activity timeline. | SR | Should | R3+ | CRM-01, COR-18 | |
| CRM-05 | Cross-module segments | Dynamic segments on Contacts using data from every entitled module (spend, owned courses, exam results, open tickets, deal stage). Extends CUS-05. | AD, SR | Could | Later | CUS-05, COR-18 | |
| CRM-06 | Email campaigns | Send campaigns to consenting segments, with templates, scheduling, open and click tracking, and unsubscribe handling. | AD | Could | Later | CRM-05, CUS-11, COR-19 | |
| CRM-07 | Web-to-lead forms | Embeddable lead forms for CMS pages and external sites, with spam protection and assignment rules. | AD, GU | Could | Later | CRM-01, ADM-11 | |
| CRM-08 | Deal to order or enrollment | Turn a won deal into a Commerce order, or into corporate seats for a course, without re-keying. | SR, SP | Could | Later | CRM-03, ORD-05, LRN-15 | |
| CRM-09 | Sales reports and forecast | Pipeline value by stage, win rate, sales cycle length and a forecast by owner and period. | AD, SR | Could | Later | CRM-03 | |

## Transport management (TMS), future module

Consignments, fleet, dispatch and delivery for tenants that run their own transport (logistics companies, distributors with their own vehicles). Proposed to start only with a committed design partner (D19, Q38).

**Integrates with**: Shipping (SHP-04, SHP-05: the tenant's own fleet becomes a carrier, TMS-09); Orders (ORD-02 line status from delivery events; ORD-13 partial shipments); Payments (PAY-09 COD reconciliation, alongside TMS-08); Warehouse (INV-11 hand-over to the fleet); Core Contact (shippers and consignees are Contacts) and timeline.

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| TMS-01 | Consignments | Create consignments (shipper, consignee, packages, weight, declared value, COD amount) manually, from a file, or from a Commerce order. | DS, SP | Could | Later | COR-06, PLT-07 | |
| TMS-02 | Vehicles and drivers | Vehicle records (type, capacity, plate, document expiry) and driver profiles (licence, availability), with expiry alerts. | DS | Could | Later | PLT-07 | |
| TMS-03 | Trips, routes and dispatch | Group consignments into trips, assign a vehicle and a driver, order the stops, and check capacity. | DS | Could | Later | TMS-01, TMS-02 | |
| TMS-04 | Driver mobile view | Drivers see the day's trips and stops on a phone and update each stop, with tolerance for poor connectivity. | DR | Could | Later | TMS-03 | |
| TMS-05 | Tracking events and public tracking | Status events (picked up, in transit, out for delivery, delivered, failed) with time and location, and a public tracking page for consignees. | DR, CU | Could | Later | TMS-04 | |
| TMS-06 | Proof of delivery | Signature, photo, recipient name and COD collected, captured at the stop and attached to the consignment. | DR, DS | Could | Later | TMS-04 | |
| TMS-07 | Freight rates and cost | Rate cards by customer, lane, weight and service. The price of each consignment and the cost of each trip. | DS, AC | Could | Later | TMS-01 | |
| TMS-08 | Driver cash settlement | Reconcile the COD and fees collected by drivers against delivered consignments. | AC, DS | Could | Later | TMS-06 | |
| TMS-09 | Own-fleet delivery for Commerce | When a tenant has both Commerce (with Shipping) and TMS, its own fleet appears as a carrier: Commerce shipments become consignments, and TMS tracking updates the order line. | SP, DS | Could | Later | TMS-05, SHP-04 | |

## Ticketing (TKT), future module

A helpdesk on the shared Contact. Proposed as the first future module (D19). It supersedes the former CUS-09 and takes over the CUS-08 inbox for tenants that are entitled to it.

**Integrates with**: Orders (ORD-03, ORD-08: tickets opened from an order or a return); Learning (LRN-06: tickets from a course); Assessment (ASM-11: tickets about a result); Customers (CUS-08 contact form becomes a ticket channel); Core Contact, timeline and notification centre (COR-06, COR-18, COR-19).

| ID | Feature | Description | Actors | MoSCoW | Release | Depends on | Decision |
|---|---|---|---|---|---|---|---|
| TKT-01 | Tickets | A requester (a Contact), subject, conversation, status (new, open, pending, solved, closed), priority, tags and internal notes. | AG, CU | Should | R3+ | COR-06, PLT-07 | |
| TKT-02 | Queues and assignment | Queues per team, manual and round-robin assignment, and "my tickets" and "unassigned" views. | AG, AD | Should | R3+ | TKT-01 | |
| TKT-03 | Email-to-ticket channel | Each tenant gets a support address (or forwards its own). Inbound email creates or threads tickets, and agent replies go out by email. | AG, CU | Should | R3+ | TKT-01, COR-19 | |
| TKT-04 | Web form and "My requests" | The storefront contact form creates tickets (replacing the CUS-08 inbox for entitled tenants), and customers follow their requests in their account. | CU, GU | Should | R3+ | TKT-01, CUS-08 | |
| TKT-05 | Links to orders, enrollments and results | Open a ticket from an order, a course or an exam result (was CUS-09). Agents see the linked records and can open them, and the ticket appears on the Contact's timeline. | CU, AG | Should | R3+ | TKT-01, ORD-03, LRN-06, COR-18 | |
| TKT-06 | SLAs | First-response and resolution targets by priority, business hours and holidays, with breach warnings and escalation. | AG, AD | Should | R3+ | TKT-02 | |
| TKT-07 | Canned replies and macros | Reusable replies with placeholders, and macros that set fields and reply in one action. | AG | Could | Later | TKT-01 | |
| TKT-08 | Satisfaction survey | A one-question satisfaction survey when a ticket is solved, with results per agent and queue. | CU, AD | Could | Later | TKT-03 | |
| TKT-09 | Helpdesk reports | Volume, backlog, response and resolution times, and SLA compliance by queue and agent. | AD | Could | Later | TKT-06 | |

## Proposed release roadmap

### MVP: "One platform, two tenants, two module sets, end to end"
**Goal**: on one deployment, the operator signs in with MFA to the operator console on the central domain, creates two tenants and assigns each a plan. The house tenant (COR-25) exists alongside them as an ordinary tenant.
- **Tenant A, "mixed store"** (Commerce with Warehouse and Shipping, CMS, Learning, Assessment): the tenant admin creates a physical product and a course that contains a quiz. A signed-in customer buys both in one order through the tenant's online gateway. The physical line is reserved, shipped and delivered. The course line creates an enrollment, the learner studies the lessons, passes the quiz, and the course becomes complete.
- **Tenant B, "academy"** (Learning and Assessment only): the tenant admin builds a course with a quiz and enrolls a learner manually. The learner completes the course. Nothing of Commerce or CMS is visible in tenant B's storefront, back office or API.
- Neither tenant can see or reach the other's data, and both are served on their own subdomains.

**Tenant billing is manual and offline at the MVP** (D14). The operator assigns plans in the console and invoices pilot tenants outside the system. The billing contract, subscriptions and tenant invoices through an external provider come in R2 (COR-10, COR-11).

**Onboarding is operator-assisted** (D22). The MVP already contains the cheap extension points for self-service, folded into existing items: the single idempotent `ProvisionTenant` entry point and the lifecycle status set (COR-05), the public plan fields (COR-04) and the reserved host names (COR-02). No signup screen is built before wave SS.

**Each tenant has its own database from the first tenant on** (D23). Provisioning creates and migrates it (COR-05), and every deploy migrates all tenant databases (COR-27).

**Includes (47)**:
- Platform Core: COR-01, COR-02, COR-03, COR-04, COR-05, COR-06, COR-25, COR-27
- Tenant configuration and product types: PLT-02, PLT-03, PLT-05, PLT-09, PLT-12, PLT-15, PLT-16
- Admin: ADM-01, ADM-04
- Catalog: CAT-01, CAT-02, CAT-03
- CMS: CMS-01, CMS-03
- Customers: CUS-01
- Storefront: SF-01, SF-02, SF-03, SF-04, SF-05
- Payments: PAY-01, PAY-02
- Orders: ORD-01, ORD-02, ORD-03
- Inventory and shipping: INV-01, INV-02, INV-03, SHP-01
- Learning: LRN-01, LRN-02, LRN-03, LRN-05, LRN-06, LRN-07a
- Assessment: ASM-01, ASM-06, ASM-07, ASM-08

Compared with the previous draft (46 items): plus COR-27 (tenant schema rollout), which a database per tenant makes necessary from the first deploy (D23); COR-01 and COR-05 changed in scope (isolation by database, provisioning that creates and migrates the tenant database) rather than adding items. Compared with the draft before that (45 items): plus COR-25 (house tenant). COR-02, COR-03, COR-04 and COR-05 grew in scope (reserved names, operator MFA and session controls, public plan fields, the single provisioning entry point and the lifecycle status set) instead of adding items. Compared with the single-tenant draft (39 items): plus COR-01 to COR-06, COR-25 and LRN-07a; minus PLT-01, which moved to R2 because entitlements (COR-04) now do its MVP job.

The delivery order and internal milestones are in `backlog.md`. This MVP is large (47 features), and the milestones give demo points along the way. If it needs to shrink, the first cuts are still SF-01 (the listing page can serve as home), CMS-03 (a fixed menu) and LRN-03 (text and file lessons only until video hosting is decided). Cutting these weakens the demo but not the proof. **None of the COR items should be cut**: retrofitting tenancy, isolation and entitlements is the most expensive rework on the platform. COR-25 is the cheapest COR item and could slip to early R2 if needed, but it is also the first real tenant our own team uses every day.

**Releasable when**: every MVP item has a passed `qa-report.md`, the questions marked "MVP" below are answered, and these staging runs pass on one deployment:
- (a) tenant A: a physical product and a course with a quiz bought in one order and fulfilled end to end;
- (b) tenant B: a learner enrolled manually completes a course with a quiz, and no Commerce or CMS feature is reachable for tenant B through the UI, the API or direct URLs;
- (c) isolation: users of each tenant cannot see or reach the other tenant's data through the UI, the API, search, files, emails or background jobs, each tenant's data is in its own tenant database, and the automated cross-tenant tests pass;
- (d) the operator signs in with MFA on the central domain (and tenant staff cannot), creates a third tenant from the console, and changes its plan without editing the database, and the entitlements change at once. Repeating the same provisioning request does not create a second tenant or a second database;
- (e) the house tenant exists on the internal plan with its own tenant database, its staff sign in through the normal back office with their own staff identities, and it is isolated like any other tenant;
- (f) a deploy with a new tenant migration migrates every tenant database, the console shows each tenant's schema version, and a migration that fails for one tenant does not stop the others.

### R2: "Run paying tenants in production"
**Goal**: automate the SaaS business (tenant lifecycle, the billing contract with an external billing provider, custom domains, operator roles, aggregated platform metrics and impersonation) and run real tenants: staff roles and instructors, COD and bank transfer, carrier fulfilment, VAT invoicing, returns and refunds, standalone paid tests, richer learning and assessment, the shared timeline and notifications, and basic growth tools. R2 is deliberately over-proposed (89 items) so that the product owner can cut it. It is now realistically two releases. Suggested themes, in priority order:
1. **SaaS operations**: COR-08, COR-10, COR-11, COR-07, COR-12, COR-13, COR-14, COR-26, COR-09, COR-15, COR-16, PLT-01, PLT-13.
2. **Team and control**: ADM-02, PLT-07, ADM-03, ADM-09, ADM-11, ADM-12.
3. **Payments and finance**: PAY-03, PAY-04, PAY-06, PAY-07, PAY-10, PAY-11, PAY-12, RPT-03.
4. **Learning depth**: LRN-04, LRN-07b, LRN-08, LRN-09, LRN-10, LRN-11, LRN-12, LRN-13.
5. **Assessment depth and paid tests**: ASM-02, ASM-03, ASM-04, ASM-05, ASM-09, ASM-10, ASM-11, ASM-12, ASM-13.
6. **Physical fulfilment**: INV-05, INV-06, INV-10, INV-11, SHP-02, SHP-03, SHP-04, SHP-05, PLT-10, ORD-08, ORD-09, ORD-12.
7. **Operations, customer care and the unified customer view**: ORD-04, ORD-05, CUS-02, CUS-03, CUS-04, CUS-08, CUS-10, ADM-05, PLT-11, COR-17, COR-18, COR-19.
8. **Discovery, conversion and content**: SF-06, SF-07, SF-08, SF-09, SF-10, CAT-04, CAT-05, CAT-07, CAT-09, CAT-11, CAT-12, PRM-01, PLT-04, PLT-17, CMS-02, CMS-05, CMS-06, ADM-10, INT-01, RPT-01, RPT-02.

If R2 has to be split, the proposed cut is: **R2a** = themes 1–3 plus the Must items (what a paying tenant cannot live without), **R2b** = the rest.

### R3: "Scale, open up and add the first new module" (the Should items in R3+, 23)
- **Platform**: COR-21 and COR-22 (public API and webhooks), COR-23 (tenant database placement in a region or cluster, and moves between clusters).
- **Ticketing (first future module)**: TKT-01 to TKT-06. The house tenant (COR-25) adopts it for tenant support as soon as it ships, replacing support by email.
- **CRM core**: CRM-01 to CRM-04. The house tenant adopts it for our own leads and sales.
- **Commerce and learning depth**: PLT-18, INV-04, INV-08, INV-09, PAY-09, SHP-06, ORD-06, CAT-08, CMS-04, ASM-14. These cover bundles, multiple warehouses, COD remittance reconciliation, failed deliveries, merchandising and scheduled exams. INV-04, INV-08 and INV-09 move into R2 if a pilot tenant has several warehouses at launch (Q16).

### SS: "Self-service signup and payment" (12, after R3, once the platform is stable)
**Goal**: a prospect finds a plan on the public pricing page, signs up, verifies the email, picks a plan and a subdomain, pays or starts a trial, and gets a working tenant without anyone at our company touching it; tenant admins upgrade, downgrade and cancel on their own.
- **Funnel**: SIGN-01 pricing page, SIGN-02 signup page, SIGN-03 email verification, SIGN-04 plan choice, SIGN-05 subdomain picker.
- **Pay and provision**: SIGN-06 subscription checkout, SIGN-07 automatic provisioning, SIGN-08 trial start and conversion.
- **Self-service account changes**: SIGN-09 upgrade and downgrade, SIGN-10 cancellation.
- **Abuse controls (release gate)**: SIGN-11 rate limits and CAPTCHA, SIGN-12 manual approval switch.

**Why last (D22).** Self-service multiplies whatever is not yet stable: the pricing model, billing, onboarding content, support load and abuse. Operator-assisted onboarding of the pilots first tells us which plans sell, where new admins get stuck, and what the onboarding academy must cover. SS adds no new foundations: it reuses COR-02, COR-04, COR-05, COR-08, COR-10, COR-11, COR-25 and PLT-12/PLT-13, which is why those carry the extension points now.

**Starts when** the entry criteria in Q42 hold (proposed: R2a has shipped; tenant billing has run through the external provider for at least three months with no manual correction of lifecycle states; no cross-tenant isolation incident in the last six months; at least ten tenants onboarded through COR-05; the onboarding checklist and academy exist).

**Releasable when** every SS item has a passed `qa-report.md`, Q39, Q40 and Q46 (cost guard for tiny tenants, since every signup gets its own database) are answered, and these staging runs pass: (a) a prospect goes from the pricing page to a working tenant with a paid subscription, and to a trial tenant, without operator action; (b) with manual approval on, the same signup waits for an operator; (c) repeated or replayed requests (double submit, payment webhook replay) never create a second tenant or subscription; (d) reserved and taken subdomains are refused; (e) a bot run against signup is throttled and blocked.

**Rollout**: launch with the manual approval switch on (SIGN-12), then switch to automatic provisioning once the approval queue shows an acceptable abuse rate.

### Later (the Could items in R3+, and the rows marked Later, 78)
Unscheduled: items are pulled forward only on evidence. The operator dashboard; subscriptions and memberships, corporate seats, learning paths, SCORM, proctoring, advanced promotions and loyalty, marketplaces and accounting integrations, B2B, SMS/Zalo, advanced inventory and advanced reports; CRM segments, campaigns, forms and forecasting; Ticketing macros, surveys and reports; and the whole **TMS** module, which starts only with a design partner (D19, Q38).

## Documentation plan (pending approval)

Items 1 and 2 are under way now (ADR-0004 to ADR-0008). Everything else waits until the product owner has marked the Decision column. Then, in this order:

| # | Document | Owner | Path (proposed) | Why at this point |
|---|---|---|---|---|
| 1 | Approved vision and catalogue; MVP backlog in delivery order; first sprint plan | product-manager | `docs/product/` | Fixes the scope. Vision and catalogue revised for the SaaS pivot (this revision) |
| 2 | **Strategic ADRs**: **ADR-0004 multi-tenant SaaS** (one shared deployment, tenant resolution by subdomain and custom domain; its pooled data placement is superseded by ADR-0008), **ADR-0008 central database plus one database per tenant** (D23, being written by the tech-architect: registry-driven database selection, provisioning of tenant databases, tenant schema rollout, per-tenant backup, restore, export and purge), **ADR-0005 modular monolith and module boundaries** (bounded contexts, per-module schemas, public interfaces and domain events), **ADR-0006 deployment and scaling** (Laravel Cloud, 12-factor, process roles), and **ADR-0007 control plane and house tenant**, **accepted by the product owner on 2026-12-03** (operator console on the central domain with stricter security, house tenant, Core billing contract, operator cross-tenant access limited to aggregated metrics and audited impersonation) | tech-architect | `docs/architecture/adr/` | Every MVP feature, starting with COR-01, sits on these decisions. ADR-0007 shapes COR-03, COR-04, COR-05 and COR-25 in the MVP |
| 3 | **Platform ADRs still to write**: plans and module entitlements (how entitlement checks reach every surface), product types and fulfilment strategy, the provider registry with per-tenant credentials, and the shared Contact as part of Core. For R2: the **tenant billing provider ADR** (Q40, before COR-10). For SS: where the signup flow lives (central domain versus the house tenant's CMS pages) and its abuse controls | tech-architect | `docs/architecture/platform.md`, `docs/architecture/adr/` | Needed before COR-04, COR-06, PLT-09 and PLT-15 reach architecture (G2); the billing ADR before COR-10; the signup ADR before SS planning |
| 4 | **Domain model and bounded contexts**: Core (tenant, plan, entitlement, Contact, timeline, notifications) and each module's entities, ownership, public interfaces and events (for example order line paid → enrollment created; any module → timeline entry) | tech-architect | `docs/architecture/domain-model.md` | Stops modules from overlapping, and fixes what "Core" owns before CRM and Ticketing arrive |
| 5 | **Roles and permissions matrix** (single document: `docs/architecture/roles-and-permissions.md`), split into **platform roles** (operator super-admin, support, billing) and **tenant roles** (tenant admin and staff roles, per entitled module), per release, including what the operator can do in a tenant (impersonation) | tech-architect writes, product-manager reviews | `docs/architecture/roles-and-permissions.md` | Needed by COR-03 and ADM-01 now, and by PLT-07, COR-12 and every back-office feature |
| 6 | **State machines**: tenant lifecycle (`pending_verification`, `pending_approval`, `pending_payment`, trial, active, past due, suspended, cancelled, deleted; the full set is fixed now so that SS adds no states, ADR-0007), order and order line, payment, stock (movement and reservation), enrollment, exam attempt. Subscription, shipment and return follow in R2 | tech-architect, with the business analyst | `docs/architecture/state-machines.md` | Orders, payments and stock must be idempotent and transactional (`AGENTS.md`). The tenant lifecycle drives suspension and deletion everywhere |
| 7 | **Integration and cross-cutting ADRs**: money and currency, localisation, file and video storage/hosting, email provider and per-tenant sender identity, first payment gateway. Later: search, certificates (PDF), carrier, e-invoice provider, tenant billing provider | tech-architect | `docs/architecture/adr/` | Each one is a precondition for specific MVP features (see the questions below) |
| 8 | **Non-functional baseline**: tenant isolation testing, noisy-neighbour limits (including database connections per cluster), per-tenant database backup and restore, tenant schema rollout time, availability, performance, security, privacy and data retention, data residency, video content protection, exam integrity | tech-architect, with the product-manager | `docs/architecture/nfr.md` | Shared targets for the business analyst and QA. Isolation tests are part of every QA report |
| 9 | **Tenant onboarding guide**: how the operator creates a tenant (plan, template, first admin, domain, providers, demo data), and how the house tenant is set up and used (COR-25). Replaces the former "client onboarding guide". Becomes the script that SS automates | product-manager, with the tech-architect | `docs/product/tenant-onboarding.md` | Captures the "set up a new client quickly" promise. Drafted alongside COR-05, COR-25, PLT-03 and PLT-12 |
| 10 | **Per-feature requirements**, in MVP delivery order (`/feature …`, starting with COR-01) | business-analyst | `docs/features/F-NNN-<slug>/` | The delivery workflow proper |

Items 3–9 should be short, living documents. Only the MVP-relevant parts are needed before the first `/feature`. The rest is filled in as R2 is planned.

## Assumptions & open questions

"Blocks" names the features whose requirements (G1) cannot be approved without an answer, or "MVP" when the answer is needed before the MVP can be released. "Assumed for now" is what the team uses until the product owner answers.

### SaaS, tenancy and business model

| # | Question | Assumed for now / recommendation | Blocks |
|---|---|---|---|
| Q2 | **Tenancy.** Single-tenant per client or multi-tenant SaaS? | **Superseded by ADR-0004 and ADR-0008.** Answered: multi-tenant on one shared deployment, storefronts resolved by subdomain and custom domain (D9), with one central database plus one database per tenant from day one (D23, which replaced the earlier pooled database with row-level security and the silo option). The earlier single-tenant recommendation is withdrawn. | Answered |
| Q28 | **Product name and platform domain.** **Name decided (product owner, 2026-12-03): Corevia.** The repository stays `ecom`. Domains are proposed in ADR-0007 "Domain map" (platform hosts on `corevia.com`, plus `corevia.vn`; tenant storefront subdomains on a separate registrable domain). They still need an availability and trademark check (VNNIC, a .com registrar, NOIP, WIPO) and registration. | Name: Corevia. Domains: use a placeholder staging domain until registered. | MVP (COR-02 needs the platform domain before production; the central domain `admin.<platform-domain>` (COR-03) and the house tenant's marketing site on `www.` (COR-25) need the name and the domain) |
| Q29 | **SaaS pricing model.** Per module (bundled tiers), per staff seat, per usage (orders, active learners, storage), or a hybrid? Is there a free tier or only a time-limited trial? | Recommendation: module-based tiers with usage limits (COR-09), and per-seat pricing only for extra staff. Avoid pure usage pricing at first: it is hard to bill while billing is offline. Trial only, no free tier (the trial's card requirement is Q39). The proration rule for upgrades and downgrades is part of this answer. | COR-04 (plan structure and public fields), COR-09, COR-10, COR-11, SIGN-01, SIGN-09 |
| Q30 | **Tenant billing payments.** Does our company need its own payment gateway account for billing tenants, separate from the tenants' own gateways? Recurring card charges, bank transfer, or invoices on account? Which e-invoice provider issues our VAT invoices to tenants? | Yes: a separate platform merchant account and our own e-invoice provider (D20). Bank transfer against an invoice at first; recurring card charges later. The provider choice itself is Q40, and whether we issue VAT invoices to tenants is Q41. | COR-11, Q40, Q41. Needs a finance answer. |
| Q31 | **Data residency.** Must some or all tenants' data be stored in Vietnam (or another country)? Do Vietnamese rules on data localisation and cross-border transfer of personal data apply to us or to specific tenants (for example education or public-sector clients)? | Not decided. Pick a hosting region acceptable to the pilot tenants for the central database and the default cluster of tenant databases. Since every tenant has its own database (D23), stricter needs are met by placing that tenant's database in a region or cluster that satisfies them (COR-23). Whether the central database, which holds staff identities and billing contacts, must also sit in a specific country is part of this question. Flag for tech-architect (hosting region in ADR-0006 and ADR-0008, Q44) and for legal. | MVP (hosting region before the first real tenant), COR-23 |
| Q32 | **Target tenants and sales motion.** Small businesses that sign up on their own, or mid-sized clients onboarded by our team? Which verticals first (retail, training centres, corporate training)? | **Partly answered by D22**: sales-led and operator-assisted first (our team onboards a few pilot tenants in Vietnam); public self-service signup is the last wave (SS, SIGN-01–SIGN-12). Still open: which verticals first. | SS planning, COR-23, Q29 |
| Q33 | **Identity model (ADR-0004). Answered 2026-12-03: accepted as proposed. (a) No: a customer or learner has a separate account per tenant. (b) Yes: one staff login, with memberships in several tenants. (c) Two logins: a staff member who is also a customer of a tenant has a separate customer account. See D17.** The framework allows only one kind of signed-in user, so the architect proposes one identity store: tenant staff and platform operators are platform-level identities with memberships in tenants, and storefront customers and learners are scoped to one tenant. Product decisions needed: (a) may one person be a customer or learner of two tenants with a single login? (b) may one staff login work for several tenants (agencies, our own consultants)? (c) if a staff member is also a customer of the same tenant, is that one login or two? | Accept the proposal (D17): (a) no, two separate end-user accounts; (b) yes, through memberships; (c) two separate logins, so that staff permissions never leak into the storefront. To be recorded in the domain model. | **MVP** (COR-02, COR-03, ADM-01, ADM-02, CUS-01); must be answered before COR-03 reaches architecture |
| Q34 | **Custom domains at scale.** How are custom domains and their certificates handled on the hosting platform for hundreds of tenants, and are there limits? | Tenant self-service with DNS verification. Open technical verification in ADR-0004 (hosting TLS limits, with an edge provider as fallback); tech-architect owns it. | COR-07 |
| Q35 | **Impersonation consent.** May our support staff enter a tenant's back office without the tenant's approval each time? Impersonation itself is decided as the only operator path into tenant data (D21); the defaults are still open. | ADR-0007 proposal: a tenant setting with "reason only" (default for standard plans) or "approval required" (default for enterprise tenants); read-only by default, write access needs approval where required; 60 minutes by default, 4 hours at most; an unanswered approval request expires after 24 hours. | COR-13 |
| Q36 | **Tenant offboarding and retention.** How long is the grace period after cancellation or non-payment before suspension and before deletion? What export formats are promised? How long do backups keep a deleted tenant's data? | 30 days read-only grace after cancellation, data export available during it, then deletion. Backup expiry to be set with the tech-architect. | COR-08, COR-15, COR-16 |
| Q37 | **Module dependency rules for plans.** Can a tenant sell courses without Commerce (a simple paid enrollment)? Can Assessment be sold without Learning? Is CMS required for any public site? | Selling anything requires Commerce (D16). Assessment requires Learning or Commerce. CMS is optional: tenants without it get a minimal branded landing and sign-in page. | COR-04, plan design (Q29) |
| Q38 | **Future modules: order and design partners.** Which future module first, and is there a real tenant waiting for each? | Ticketing, then CRM. TMS only with a committed logistics design partner (D19). The house tenant (COR-25) is the first user of both. | R3 planning |
| Q39 | **Self-service trial: with or without a card?** Does a self-service trial require a payment method up front (higher-intent prospects, automatic conversion, fewer abusive signups) or not (more trials, manual conversion)? How long is it, and is it limited to one trial per business (by email domain, tax code or phone)? | Recommendation: no card, 14 days, one trial per verified email and business, with manual approval on at launch (SIGN-12) as the abuse control. Revisit once trial-to-paid conversion is measured. | SIGN-06, SIGN-08, COR-04 (trial days) |
| Q40 | **Tenant billing provider.** Which external provider bills tenant subscriptions in R2: a Vietnamese gateway with recurring charges, an international subscription-billing service, or bank transfer against e-invoices with automated reconciliation? | Decided in a separate billing-provider ADR by the tech-architect, with the finance answer to Q30. Constraints: works with our own merchant account (D20), reports the four normalised billing events, and supports VND. | COR-10, COR-11, SIGN-06 |
| Q41 | **VAT invoices to tenants.** Does our company issue VAT e-invoices to tenants for subscriptions, at which moment (on payment or per period), and through which e-invoice provider? Do foreign or non-business tenants change this? Links to Q30 and Q6. | Yes: our company issues VAT e-invoices for every paid subscription period, through our own e-invoice provider, outside the system until COR-11 automates it. Needs an accounting or legal answer. | COR-11, SIGN-06 |
| Q42 | **"Platform is stable": entry criteria for SS.** What must be true before self-service signup starts (D22)? | Proposal: R2a has shipped; tenant billing has run through the external provider for at least three months with no manual correction of lifecycle states; no cross-tenant isolation incident in the last six months; at least ten tenants onboarded through COR-05; the onboarding checklist (PLT-13) and the house tenant's onboarding academy exist. | SS planning |
| Q43 | **Single sign-on into the house tenant's portals.** Tenant admins use a second, end-user login of the house tenant for support tickets and onboarding courses (D17, ADR-0007). Is single sign-on from a tenant back office into the house portals wanted, and when? | Not at first: two logins. Revisit when Ticketing is adopted by the house tenant (R3) if support friction shows up. | COR-25 (later uses), TKT-04 for the house tenant |
| Q44 | **Postgres hosting for many databases (D23).** Which managed Postgres offering supports one database per tenant at our expected tenant count: creating databases from provisioning, per-database backup and point-in-time restore, connection limits, regions, and cost per database? **The limits of Laravel Cloud's databases (number of databases per cluster, creation through an API, per-database backups) are unknown.** | Tech-architect verifies Laravel Cloud first (in ADR-0008), with a managed Postgres provider in the chosen region as the fallback. The answer may change ADR-0006 (hosting) for the database tier only. | **MVP** (COR-05, COR-27 before the first real tenant), COR-15, COR-16, COR-23 |
| Q45 | **Target tenant count per database cluster (D23).** How many tenant databases should one cluster hold before a new cluster is opened, and what triggers a move of a busy tenant (COR-23)? | Assumed for now, aligned with the F-001 non-functional requirements (F-001 Q-12): **up to 200 tenant databases per deployment, with up to 50 active at once**, on a single cluster until Q44's measured limits (connections, migration time per deploy, backup time) say otherwise. Year one expects under 20 tenants (Q20), so this leaves headroom. Tech-architect confirms the per-cluster ceiling in ADR-0008; product owner accepts the cost. | COR-23, COR-14, COR-27 (rollout time), non-functional baseline, F-001 Q-12 |
| Q46 | **Cost guard for tiny tenants in SS (D23).** A database per tenant costs more per tenant than a pooled row set, which matters once self-service brings many small or trial tenants. Does SS need a guard: for example a minimum paid plan, trials that only get a database after verification or approval, a cap on concurrent trials, or prompt purge of expired trials? | Recommendation: yes, decide before SS planning. At minimum, provision a database only after email verification and approval (SIGN-03, SIGN-12), and purge unconverted trials on a short schedule (COR-16). Price the cheapest public plan above the per-database cost from Q44 (Q29). | SS planning, SIGN-07, SIGN-08, Q29, Q42 |
| Q1 | **Market and currency.** Is Vietnam the first market, with VND? Must tenants be able to use other currencies? | Vietnam, VND, shown without decimals. The currency is a per-tenant setting, with a single currency per tenant. | MVP (PLT-02, CAT-01). Flag for tech-architect: the currency's minor unit. |
| Q25 | **Pilot tenants.** Who are the first tenants, and which modules do they need at launch? | Two pilots that match the MVP proof: a mixed store (Commerce + CMS + Learning + Assessment) and an academy (Learning + Assessment). | MVP scope. If no pilot needs Commerce, the physical type, stock and shipping items can move to R2. |
| Q17 | **B2C or B2B as well?** Are there company accounts, corporate course seats, or invoices on account? | B2C only at first. | CUS-06, LRN-15, PAY-11, CRM-02 |
| Q18 | **Sales channels.** Do orders also come from social chat or from marketplaces (Shopee, Lazada, TikTok Shop)? Are there physical stores or a POS? | Website plus orders taken by staff (ORD-05). No marketplaces or POS. | ORD-05, INT-03, INT-04, SHP-10 |
| Q19 | **Existing tenant systems.** Do tenants use accounting or ERP software (for example MISA) that must be fed? | None at first. | INT-05 |
| Q20 | **Scale.** How many tenants in year one, and per tenant: expected orders per day, learners, simultaneous exam takers and SKUs, and peak events (flash sales, exam days)? | Under 20 tenants in year one. Per tenant: under 100 orders a day, under 5,000 learners, and under 500 simultaneous exam takers. | Non-functional baseline, COR-14, ASM-08, ASM-14 |

### Commerce

| # | Question | Assumed for now | Blocks |
|---|---|---|---|
| Q3 | **First payment gateway.** Which provider for the MVP (VNPay, MoMo, ZaloPay, PayOS, Stripe…), with which methods, and is a merchant contract or sandbox available? Is the gateway contract per tenant? | A Vietnamese gateway that covers domestic cards and QR, chosen by the product owner on commercial terms. Each tenant signs its own merchant contract and enters its credentials (PLT-09, D20). The tech-architect confirms the fit. | **MVP** (PAY-02, PLT-09) |
| Q4 | **COD.** Is COD acceptable as an R2 item (D2), or does the first physical-goods tenant need it at launch? | R2. | PAY-03. If it is needed at launch, it moves into the MVP. |
| Q5 | **Shipping.** Flat fee, or fees by zone? Which carriers (GHN, GHTK, Viettel Post, J&T, own riders)? | A flat fee, with shipments booked manually in the carrier portal at launch. | MVP (SHP-01), SHP-04 |
| Q6 | **Tax and e-invoices.** Are prices VAT-inclusive? Which VAT rates apply to physical goods and to education and training services? Which e-invoice provider (VNPT, Viettel, MISA…), and is an invoice issued per order or on request? The same question applies to our own invoices to tenants. | VAT-inclusive prices, with e-invoices issued outside the system until R2. | PAY-10, PAY-12, COR-11. Needs an accounting or legal answer. |
| Q8 | **Guest checkout.** Is it required (for physical items) at launch? | No (D3). | SF-09 |
| Q9 | **Physical product range.** Are variants, lots or expiry dates needed on day one? | Simple products only. | CAT-04, INV-14 |
| Q11 | **Cancellation, return and refund policy**, including refunds for courses and tests. Is there a refund window? Does a refund revoke access? Is a course that has been started still refundable? | Staff-only cancellation. A refund revokes access. Physical returns are handled offline until R2. | ORD-02, LRN-05, ORD-08, PAY-06 |
| Q14 | **Address format.** Free text, or structured province/ward (Vietnam's administrative units changed in 2025)? | Free text plus a required phone number in the MVP. | SF-05, SHP-02 |
| Q15 | **Stock policy.** Are backorders or pre-orders allowed? | No. | SF-04, INV-03 |
| Q16 | **Warehouses.** Do tenants have one stock location or several? Is fulfilment in-house or done by a 3PL? | One in-house warehouse per tenant (D4). | INV-04, INV-08, INV-09, INV-10, INV-11 |

### Learning and assessment

| # | Question | Assumed for now | Blocks |
|---|---|---|---|
| Q21 | **Video hosting.** Self-hosted on object storage (S3 or compatible), Vimeo, Bunny Stream, or YouTube unlisted? How much protection against downloading and sharing is needed? Is video storage counted against a tenant's quota? | Not decided. Recommendation to discuss: a managed video host with signed or private playback, one platform account with per-tenant separation. YouTube unlisted offers weak protection for paid content. | **MVP** (LRN-03), COR-09. This is also an ADR for the tech-architect. |
| Q22 | **Certificates.** What format (PDF layout, fields, signature, QR verification)? Are there any legal or accreditation requirements? | A branded PDF with a public verification link. No accreditation. | LRN-13 |
| Q23 | **Essays at MVP.** Do essay questions and manual grading need to be in the MVP? | No. Objective auto-graded questions only (D5). | ASM-03, ASM-10. If yes, both move into the MVP. |
| Q24 | **Proctoring.** Do any exams carry official weight, so that they need proctoring (webcam, browser lockdown) beyond the basic integrity of ASM-08? | No. Basic integrity only. | ASM-17, ASM-14 |
| Q26 | **Account sharing.** Should the number of devices or concurrent sessions per learner be limited, to stop paid courses and tests being shared? | No limit in the MVP. Revisit with Q21. | LRN-06, ASM-08 (non-blocking) |
| Q27 | **Who authors courses?** Tenant staff only, or external instructors with their own logins? Is there revenue sharing with instructors? | Tenant staff in the MVP (D7). Instructor accounts in R2, with no revenue sharing (parking lot). | LRN-11 |

### Organisation, language and compliance

| # | Question | Assumed for now | Blocks |
|---|---|---|---|
| Q7 | **Languages.** Which storefront languages, and which is the default? What language are the back office and the operator console in? Is content translated, or only the UI? | Vietnamese (default) and English, with UI translation only. The back office and the operator console are in English. | MVP (PLT-05), PLT-06 |
| Q10 | **Back-office team per tenant at launch.** How many people, in which roles? What can the platform operator do that a tenant admin cannot? | 1–3 full admins per tenant. Only the operator creates tenants, assigns plans and entitlements, suspends and deletes tenants and (from R2) impersonates. Tenant admins configure everything else, including payment providers. | ADM-01, COR-03, COR-04. PLT-07 moves into the MVP if limited roles are needed at launch. |
| Q12 | **Notification channels and sender identity.** Email only, or SMS and Zalo ZNS too? Does each tenant send from its own domain? | Email only. At the MVP, email goes from a platform sending domain with the tenant's name as sender; tenant sender domains come with the notification centre (COR-19). | MVP (ADM-04), COR-19, ADM-06 |
| Q13 | **Legal and compliance.** In the SaaS model each tenant is the controller of its customers' personal data and our company is the processor. We need platform terms of service, a data processing agreement and a list of sub-processors, in line with Vietnam's personal data protection rules (Decree 13/2023 and its successors). Tenants that run e-commerce sites are also generally expected to notify the Ministry of Industry and Trade and publish their policies, and online education may have its own rules. Who owns each part? | Our company owns the platform terms, the processing agreement and the sub-processor list. Each tenant owns its own policies and registrations, and provides its own policy texts. For the house tenant's data (prospects, tenant admins as house customers), our company is the **controller**, and the house tenant's privacy notice is our own (ADR-0007). | MVP (before the first real tenant; CMS-01, COR-25), CUS-10, COR-16, ADM-10, SIGN-02 |

## Parking lot (Won't have, this time)

Recorded so that they are not proposed again without new evidence:
- multi-currency within one tenant, and international shipping (see Q1);
- several storefronts or brands within one tenant, and reseller or agency tenants that manage sub-tenants;
- per-tenant code customisation or forks, and a marketplace of third-party modules (D18; use the public API and webhooks instead);
- a marketplace for third-party sellers inside a tenant, and instructor revenue sharing and payouts;
- live order status over WebSockets (the former E7 "Real-time" epic). Reconsider as a small follow-up to ORD-03 or for exam windows (ASM-14);
- product Q&A, product comparison, recently viewed items, and search autocomplete;
- buy-now-pay-later, installments and saved cards;
- referral programmes, FAQ module, announcement bars and pop-ups, content preview workflows, and bulk product editing;
- phone OTP sign-in, course announcements, and video completion thresholds;
- POS and in-store sales; native mobile apps (the TMS driver view, TMS-04, is mobile web).
