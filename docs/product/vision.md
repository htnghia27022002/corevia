# Corevia: product vision (draft)

> Draft. The product owner still has to approve it. The full list of candidate features is in `feature-catalog.md`, which is also waiting for approval.
>
> **Naming.** The product is called **Corevia** (decided 2026-12-03, Q28). "Ecom" is only the repository's code name. The product name lives in configuration and branding, never in code identifiers, because tenants show their own brand (white-label). See the domain map in ADR-0007.

## Goal

The product is a **multi-tenant, modular business platform** sold as SaaS. Client companies (**tenants**) subscribe to a **plan**, and the plan decides which **modules** they get. All tenants run on one platform. Each tenant has its own isolated data, domain, branding, settings, staff and end users.

The first modules are **Commerce** (storefront, catalog, orders, payments, warehouse and shipping), **CMS**, **Learning** and **Assessment**. A tenant can, for example, run a mixed shop that sells physical goods and courses with quizzes, or an academy with Learning and Assessment only and no Commerce. **CRM**, **TMS** (transport management) and **Ticketing** (helpdesk) are future modules. They plug into the same Core, so a tenant that adds them gets one view of each customer across every module.

## Approved strategic decisions

These decisions were made by the product owner. The tech-architect records them as ADRs. This document only states what they mean for the product.

| Decision | What it means for the product | ADR |
|---|---|---|
| **Multi-tenant on one platform.** All tenants run on one shared deployment. Tenant storefronts are reached by subdomain and by custom domain. This supersedes the earlier recommendation of one deployment per client. (ADR-0004's original data placement, a pooled database with row-level security and a silo option, is superseded by the next row.) | A new tenant is created in the operator console, not by a new deployment. | ADR-0004 |
| **One central database plus one database per tenant, from day one** (D23, 2026-12-03). The **central database** holds the control plane: tenant registry (including where each tenant's database lives), domains, plans, entitlements, operators, staff identities with memberships, billing, platform audit and usage metrics. Each tenant has its own **tenant database** for all of its data, including customer and learner accounts. Tenant databases carry no tenant column; the application loads the right database from the central registry. Accepted costs: more database connections and operations work, a migration run per tenant database on every deploy, a higher cost per tenant at self-service scale, and no cheap way back to pooling. | Isolation between tenants is physical from the first tenant and easy to explain to clients: "your data is your database". Per-tenant backup, restore, export and deletion are database operations. Every deploy rolls the schema out to every tenant database (tenant schema rollout). A tenant's database can later be placed in a chosen region or cluster for data-residency or enterprise needs. | ADR-0008 |
| **Modular monolith.** One codebase, one bounded context per module, modules talk only through public interfaces and domain events. A module becomes its own service only when its scale, team or release cadence diverge. | Modules can be switched on and off per tenant without breaking each other. A tenant without Commerce still has a working Learning module. | ADR-0005 |
| **Hosting.** Start on Laravel Cloud with a 12-factor design that can move to Kubernetes later. The same application runs in separate roles (storefront, back office, API, one worker per module queue, scheduler, real-time) that scale independently. Its queue-backend choice (Laravel Cloud managed queues, then Redis or SQS) is superseded by the NATS JetStream row below. Whether Phase 1 can stay on Laravel Cloud with NATS is still open (Q52). | A busy storefront or a heavy exam day does not slow down back-office work, and one module's background work does not hold up another's. | ADR-0006 |
| **Control plane on a central domain, and a house tenant** (D21, 2026-12-03). The operator console runs on the central domain (`admin.<platform-domain>`), is built in Platform Core rather than on a business module, and has stricter security (MFA, short sessions, an optional IP allow-list). Our own business runs as the house tenant on the same modules as clients. Tenant billing sits behind a Core billing contract: manual at the MVP, an external billing provider in R2, and possibly the house tenant's Commerce later. The operator's only cross-tenant access is aggregated read-only metrics and audited, time-limited impersonation. | Provisioning and suspension keep working when a module is broken. A stolen operator session does not expose tenant data. We use our own product every day (marketing site, onboarding academy, later support and sales), with no special code for ourselves. | ADR-0007 |
| **Self-service signup is delivered last** (D22, 2026-12-03). Clients are onboarded by the operator first; public signup and payment come in the last planned wave (SS), once the platform is stable. Cheap extension points are built now. | See "Go-to-market phases" below. | ADR-0007 |
| **Per-tenant workers, queues and file storage, managed from the control plane** (D24, 2026-12-03). A problem in one tenant must not affect other tenants. Each tenant has a **tenant infrastructure profile** in the central database, with plan defaults and per-tenant operator overrides. Tenants share the module workers, but each one gets per-tenant limits and a **circuit breaker**. Their files live under their own prefix with a **storage quota** and metering. **Dedicated queue lanes** and **dedicated buckets** (and, if the product owner agrees, client-owned buckets) come later, for tenants that need them. | One tenant's import, retry storm or broken integration slows only that tenant, never the others' order confirmations or enrollments. Operators see and adjust each tenant's limits, breaker state and storage usage in the console, but never job payloads or file contents. Tenants see their usage against their quotas (R2). MVP items COR-28, COR-29 and COR-30; R2 items COR-31 and COR-32; R3 items COR-33 and COR-34. | ADR-0009 |
| **Queue backend: NATS JetStream** (D25, 2026-12-03). All production background work runs on a NATS JetStream cluster through a queue driver we own, on every host, replacing Laravel Cloud's managed queues and Amazon SQS. Local development and CI keep the database driver. Accepted costs: a custom driver on a beta framework; NATS as a shared single point of failure, mitigated by a 3-replica cluster and a transactional **outbox** for critical jobs; and NATS operations the team must learn. Gains: native tenant subjects (exact per-tenant backlog counts and purge by tenant), failed jobs in our own database on every host, and no lock-in to AWS or Laravel Cloud. | One tenant's background work is visible and controllable at the backend itself, so the operator can see exactly how much work a tenant has waiting and clear it without touching other tenants. A payment result or the access granted after payment is never lost to a queue outage, only delayed. The platform can move from Laravel Cloud to Kubernetes or another provider without changing its queue backend. Open: whether Laravel Cloud can reach NATS and scale its workers (Q52), which may pull the Kubernetes move earlier or keep Cloud queues until it; and managed versus self-hosted NATS and its cost (Q53). MVP item COR-36, before COR-29. | ADR-0010 (choice accepted; design and verification proposed) |

### Strategic directions awaiting design

None at the moment. Directions set by the product owner are listed here until their ADR is accepted.

## Product principles

1. **Configuration, not customisation.** Every tenant runs the same code. Differences between tenants are plans, entitlements, settings, branding, templates and provider credentials. There are no per-client code forks, and every tenant database runs the same schema version. This is the price of one platform for every tenant, and it is accepted.
2. **The plan is the switch.** A plan entitles a tenant to modules (and, inside Commerce, to the Warehouse and Shipping sub-entitlements). A module that is not entitled is invisible everywhere: storefront, back office, settings, API, reports and notifications. Within its entitlements, a tenant admin may switch optional features off.
3. **Isolation is a feature.** No tenant can see, reach or infer another tenant's data. Each tenant's data lives in its own tenant database, and the central database holds only the control plane (D23). Isolation covers runtime too: a tenant that is busy or broken slows down only itself, never its neighbours (D24). Our own staff see only aggregated, read-only metrics across tenants, and reach a tenant's data only through audited, time-limited impersonation. The operator never edits tenant orders or payments directly (ADR-0007).
4. **One Contact per person, shared by every module.** Platform Core owns a shared **Contact** (also called a Party) for each person and, later, each organisation in a tenant. A Commerce customer, a Learning learner, a CRM lead or contact and a Ticketing requester all reference the same Contact. Future modules therefore get a unified customer view instead of each keeping its own copy of the person.
5. **One activity timeline and one notification centre.** Core also owns a shared **activity timeline** per Contact, to which every module writes (order placed, enrolled, quiz passed, ticket solved, deal won), and a shared **notification centre** (channels, the tenant's sender identity, templates, delivery log and preferences). Modules publish events. They do not build their own timelines or mailers.
6. **Modules stand alone, and integrate when both are present.** Learning works without Commerce. When both are entitled, a course also becomes sellable as a product. The same pattern applies later: Shipping can delegate to TMS, and Ticketing links to orders and enrollments.
7. **We run our own business on the platform.** The house tenant uses the same modules as every client, with no special code paths. If a module is not good enough for us, it is not good enough for clients.

## Go-to-market phases

1. **Operator-assisted onboarding (MVP to R3).** Our team signs up each client: the operator creates the tenant in the console on the central domain, assigns a plan, and invites the first tenant admin. Billing is manual at the MVP and runs through an external billing provider from R2. Prospects find us through the house tenant's marketing site and learn the product in its onboarding academy. This phase teaches us which plans sell, what new admins struggle with, and what support costs.
2. **Self-service signup (wave SS, last).** Once the platform is stable (entry criteria: Q42 in `feature-catalog.md`), prospects sign up on their own: public pricing page, signup, email verification, plan choice, subdomain picker, subscription checkout, automatic provisioning, trials, and self-service upgrade, downgrade and cancellation, behind rate limits, a CAPTCHA and an operator switch for manual approval (SIGN-01–SIGN-12). It launches with manual approval on.

Self-service adds no new foundations. Its extension points are built early and cheaply: one idempotent provisioning entry point used by the console now and by signup later, tenant lifecycle states that already include `pending_verification`, `pending_payment` and `trial`, public-facing plan fields (public flag, display name, description, price per period, trial days), reserved subdomain names, and the billing contract (R2).

## Actors

Actors sit at four levels. The roles matrix (to be written) is split the same way into **platform roles** and **tenant roles**.

### 1. Platform operator (our company)
- **Platform operator** (super-admin): our staff in the **operator console** (the control plane) on the central domain, `admin.<platform-domain>`, which is separate from every tenant's back office. Signs in with MFA, on short sessions, optionally only from allowed IP addresses. Creates tenants, assigns plans and entitlements, adjusts each tenant's infrastructure profile (limits, circuit breaker, storage quota), manages the tenant lifecycle (trial, suspension, deletion) and, from R2, tenant billing. Sees other tenants only through aggregated metrics and, from R2, audited impersonation; never edits a tenant's orders or payments.
- Later, platform roles split into **super-admin**, **support** (may impersonate a tenant staff user, with an audit trail) and **billing**.
- **The house tenant.** Our company's own business is a tenant too (the "house tenant", or "tenant zero"). Our staff work in it with separate staff identities through the normal back office, like any client's staff: CMS for the marketing site and Learning for the onboarding academy from the MVP, Ticketing for tenant support and CRM for leads and sales from R3. Admins of client tenants are end users (customers, learners, ticket requesters) of the house tenant, with a separate login.
- **Prospect** (from wave SS): a visitor of the marketing site who signs up on their own and becomes a new tenant's first admin.

### 2. Tenant admin
- **Tenant admin**: the client's owner or administrator, with full access to their own tenant's back office. Manages settings, branding, domains, providers, staff and roles, and sees the tenant's plan, usage and invoices.

### 3. Tenant staff roles
Staff of a tenant, each limited to the modules the tenant is entitled to:
- **Content editor**: CMS pages, banners, menus, blog and SEO content.
- **Order/support staff**: orders, returns, customer enquiries and manual enrollments.
- **Warehouse staff**: stock, receiving, transfers, picking, packing and shipping.
- **Accountant**: payments, refunds, reconciliation, tax and invoices.
- **Instructor**: authors and teaches courses, answers learner questions, and grades essays.
- Future modules add: **sales rep** (CRM), **dispatcher** and **driver** (TMS), **support agent** (Ticketing).

### 4. End users of a tenant
- **Guest**: browses the tenant's storefront, previews free lessons and fills a cart.
- **Customer**: has an account with the tenant, places orders and sees order history.
- **Learner**: a customer or invited person who is enrolled in a course or entitled to test attempts.
- Every end user is a **Contact** in the tenant.

**Identity (ADR-0004, D17, Q33; placement per D23, ADR-0008).** Tenant staff and platform operators are platform-level identities in the **central database**, with **memberships** in tenants, so one staff login can serve several tenants. Customers and learners are accounts in **the tenant's own database**: the same email used with two tenants means two separate accounts.

The MVP has the platform operator (one role), tenant admins (including the house tenant's), guests, customers and learners. Tenant staff roles come with roles and permissions in R2 (PLT-07). Platform roles come in R2 (COR-12). Prospects arrive with self-service signup in wave SS.

## Module map

| Module | Contents | Availability | Catalogue domains |
|---|---|---|---|
| **Platform Core** | Tenants, plans and entitlements, domains, the central database and the tenant databases, the control plane (operator console on the central domain, provisioning of tenant databases, tenant schema rollout, tenant infrastructure profiles with per-tenant queue limits, circuit breakers, storage quotas and later dedicated lanes and buckets, lifecycle, billing contract, aggregated metrics, impersonation grants), the house tenant setup, self-service signup (wave SS), tenant settings and branding, back-office access and staff, shared Contact, activity timeline, notification centre, end-user accounts, audit, exports, public API and webhooks | Always on for every tenant. The control plane never depends on a business module | COR, SIGN, PLT (tenant configuration), ADM, CUS, RPT-01, INT-06 |
| **Commerce** | One module (one bounded context, ADR-0005) with the sub-modules **Catalog**, **Orders**, **Payments** (incl. tax and invoicing), **Warehouse** and **Shipping**, plus the storefront, product types, promotions and commerce reports and integrations. Catalog, Orders and Payments are always included. Warehouse and Shipping are **sub-entitlements** a plan can leave out | Per plan | SF, CAT, ORD, PAY, INV, SHP, PRM, PLT product types (PLT-09–11, PLT-15–19), RPT-02–08, INT-01–05, INT-07 |
| **CMS** | Pages, menus, banners, SEO, blog, media and landing pages | Per plan | CMS |
| **Learning** | Courses, lessons, enrollment, access rules, progress and certificates | Per plan | LRN |
| **Assessment** | Question bank, quizzes and exams, attempts, grading and results | Per plan | ASM |
| **CRM** (future) | Leads, organisations, deals pipeline, activities, segments and campaigns | Per plan, R3+ | CRM |
| **TMS** (future) | Consignments, vehicles and drivers, trips and dispatch, tracking, proof of delivery and freight cost | Per plan, Later | TMS |
| **Ticketing** (future) | Tickets, queues and assignment, SLAs, email-to-ticket, canned replies, links to orders and enrollments | Per plan, R3+ | TKT |

How the modules connect (through Core and events, never directly into each other's data):
- **Learning + Commerce**: a course becomes a sellable product type, and a paid order line creates an enrollment. Without Commerce, staff enroll learners.
- **Assessment + Learning**: quizzes are embedded in courses. **Assessment + Commerce**: standalone paid tests.
- **TMS + Commerce (Shipping)**: a tenant's own fleet can act as a carrier for Commerce shipments.
- **Ticketing + Commerce / Learning**: tickets link to orders, enrollments and exam results.
- **CRM + everything**: CRM works on the shared Contact and reads the activity timeline. A won deal can become an order or corporate seats.
- **The house tenant + modules**: our own business uses CMS (marketing site), Learning and Assessment (onboarding academy), and later Ticketing (tenant support) and CRM (leads and sales), exactly as a client would. Tenant billing does not run on the house tenant's Commerce until Commerce supports subscriptions and the switch criteria of ADR-0007 hold.

## Domains (proposed, not approved)

| Domain | Prefix | Module | Summary | Relevant Laravel Go capabilities |
|---|---|---|---|---|
| Platform Core (SaaS) | COR | Core | Tenants, central and tenant databases, tenant schema rollout, tenant resolution and domains, plans and entitlements, tenant infrastructure profiles (queue limits, circuit breakers, storage quotas, dedicated lanes and buckets), operator console (control plane), house tenant, lifecycle and billing of tenants, aggregated platform metrics, impersonation, shared Contact, activity timeline, notification centre, public API and webhooks, tenant export and deletion, rate limiting | middleware, auth, database, queues, events, mail |
| Self-service signup | SIGN | Core | Pricing page, signup, email verification, plan choice, subdomain picker, subscription checkout, automatic provisioning, trials, self-service plan changes and cancellation, abuse controls (wave SS) | auth, mail, rate limiting, http-client |
| Tenant configuration and product types | PLT | Core / Commerce | Tenant settings, branding, localisation, roles, feature switches, provider configuration, templates and demo data; the product type and fulfilment framework (Commerce) | config, auth policies, service wiring |
| Storefront | SF | Commerce | Customer-facing browsing, cart and checkout | Inertia pages, session |
| CMS | CMS | CMS | Pages, banners, menus, blog and SEO content | models, filesystem |
| Catalog | CAT | Commerce | Products, categories, variants, media, pricing and reviews | models, search, pagination, filesystem |
| Learning (LMS) | LRN | Learning | Courses, lessons, enrollment, access rules, progress and certificates | models, queues, filesystem |
| Assessment | ASM | Assessment | Question bank, quizzes and exams, attempts, grading and results | models, transactions, scheduled tasks |
| Orders | ORD | Commerce | Order lifecycle, line fulfilment and returns | transactions, durable workflows |
| Customers and end-user accounts | CUS | Core | End-user accounts, addresses, contact profiles, segments and data rights | auth, models |
| Payments | PAY | Commerce | Gateways, COD, refunds, reconciliation, tax and e-invoices | http-client, queues, idempotency |
| Warehouse / Inventory | INV | Commerce (optional) | Warehouses, stock levels and movements, receiving, transfers, picking and packing | transactions, models |
| Shipping | SHP | Commerce (optional) | Fees, carriers and tracking | http-client, queues |
| Promotions | PRM | Commerce | Coupons, automatic promotions and loyalty | models, transactions |
| Reporting | RPT | Core / Commerce | Dashboards and reports | queries, queues (exports) |
| Administration | ADM | Core | Tenant back-office access, staff, notifications, audit and compliance | auth, mail, notifications |
| Integrations | INT | Commerce / Core | Analytics, feeds, marketplaces, accounting and chat | http-client, queues |
| CRM | CRM | CRM (future) | Leads, organisations, deals, activities, segments, campaigns | models, queues, mail |
| Transport management | TMS | TMS (future) | Consignments, fleet, dispatch, tracking, proof of delivery, freight cost | models, queues, filesystem |
| Ticketing | TKT | Ticketing (future) | Tickets, queues, SLAs, email channel, canned replies | mail, queues, scheduled tasks |

## Glossary

| Term | Meaning |
|---|---|
| Platform | The whole SaaS product: Core plus all modules, run by our company for many tenants |
| Platform operator | Our company's staff, working in the operator console. Creates and manages tenants, plans and entitlements. Never a tenant user |
| Operator console | The platform operator's user interface to the control plane, on the central domain, separate from every tenant's back office. Requires MFA, uses short sessions and can be limited to allowed IP addresses (ADR-0007) |
| Control plane | The Platform Core part that runs the platform as a business across tenants: tenant registry and provisioning, plans and entitlements, tenant infrastructure profiles, lifecycle, domains, the billing contract, aggregated metrics, impersonation grants and the platform audit. It only touches the central database and never depends on a business module (ADR-0007, ADR-0008) |
| Central domain | The platform's own hosts, separate from tenant hosts: `admin.` (operator console), `app.` (tenant back offices), `api.` (public API) and `www.` (marketing site of the house tenant). These names can never be tenant subdomains |
| House tenant | The tenant in which our company runs its own business ("tenant zero" as a nickname). An ordinary tenant on an internal plan with every module, isolated like any other, excluded from tenant billing, automatic lifecycle transitions and platform revenue metrics. No module has special code for it (ADR-0007) |
| Billing contract | The Core interface between the tenant lifecycle and whatever bills tenants: manual at the MVP, an external billing provider from R2, and possibly the house tenant's Commerce later. The lifecycle reacts only to normalised billing events (ADR-0007) |
| Platform metrics | Aggregated, read-only usage figures per tenant and period (for example GMV, active learners, storage), reported by modules. With impersonation, the operator's only view across tenants. They hold no personal data |
| Self-service signup | Public signup and payment by new clients without operator involvement (pricing page, signup, verification, plan and subdomain choice, checkout, automatic provisioning, trials, self-service plan changes), delivered last in wave SS (D22) |
| Provisioning | Creating a tenant: registering it in the central database, creating and migrating its tenant database, and setting up its entitled modules, through one idempotent entry point (`ProvisionTenant`) used by the operator console and, later, by self-service signup |
| Tenant lifecycle status | The state of a tenant: pending verification, pending approval, pending payment, trial, active, past due, suspended, cancelled. The full set exists from the MVP; automated transitions come in R2 |
| Tenant | A client company that subscribes to the platform. All of its data, users, settings and domains belong to it and are isolated from other tenants |
| Tenant admin | The owner or administrator of a tenant, with full access to that tenant's back office only |
| Tenant staff | People who work in a tenant's back office under a tenant role (content editor, accountant, instructor and so on) |
| End user | A guest, customer or learner of a tenant. End-user accounts are scoped to one tenant |
| Plan | A subscription package that defines which modules a tenant is entitled to, its usage limits and, from R2, its charged price. Public plans also carry a display name, a description, a price per period and trial days for the pricing page; internal plans (such as the house tenant's) are never listed |
| Module | A bounded business capability (Commerce, CMS, Learning, Assessment, and later CRM, TMS, Ticketing) that can be entitled per tenant. Platform Core is always on |
| Sub-module / sub-entitlement | A part of a module. Where a plan can include or leave it out, it is a sub-entitlement of that module (Warehouse and Shipping in Commerce, ADR-0005), not a separate module |
| Membership | The link between a platform-level staff identity and a tenant, carrying that person's tenant role (proposed, ADR-0004) |
| Client deployment | **Superseded by ADR-0004.** Formerly "one configured instance of the platform per client", from the earlier single-tenant recommendation. Replaced by *tenant*. Every tenant now has a dedicated *tenant database* inside the shared deployment (D23, ADR-0008) |
| Module entitlement | The right of a tenant, given by its plan, to use a module or a sub-entitlement within it. A module that is not entitled is invisible everywhere for that tenant |
| Feature switch | A tenant admin's choice to turn off an optional feature (for example Blog or Reviews) within the tenant's entitlements |
| Usage limit / quota | A plan limit on usage (for example staff seats, active learners, storage) with warnings and enforcement. The infrastructure limits (background work, storage) are held in the tenant infrastructure profile |
| Tenant infrastructure profile | The control-plane record, one per tenant in the central database, of the runtime resources the tenant may use and where they live: background-work limits, circuit-breaker thresholds, scheduled-work limits, storage quota and maximum upload size, worker lane and storage location. Values come from the plan's defaults unless the operator sets a per-tenant override, with a reason and an audit entry (D24, COR-28, ADR-0009) |
| Queue lane | A pool of workers that runs background work. By default each module's work runs on a **shared lane** used by all tenants, with a fair share per tenant (COR-29). A tenant can be given a **dedicated lane** for chosen modules, with its own capacity (COR-33); on NATS JetStream a dedicated lane is its own stream. Moving a tenant between lanes loses or repeats no work |
| Fair share (per-tenant job limit) | The per-tenant limits on concurrent jobs and jobs per minute in each shared module queue, taken from the tenant infrastructure profile. Work over the limit is delayed, never dropped, so one busy tenant cannot hold up the others (COR-29) |
| Circuit breaker | An automatic switch per tenant (and at least per module) that pauses a tenant's background work when it keeps failing, so that the work is kept instead of being retried in a loop that loads the shared workers. It tries again after a cool-down, and the operator can close or open it by hand. Other tenants are never affected (COR-29; what the tenant sees: Q50) |
| NATS JetStream | The production queue backend (D25, ADR-0010): a replicated message store that holds every queued job, workflow step and broadcast until a worker has finished it. It runs as a 3-node cluster (managed in Phase 1, self-hosted on Kubernetes in Phase 2, Q53), and the platform talks to it through its own queue driver (COR-36). Local development and CI use the database instead |
| Stream | A named, replicated store of queued work in NATS JetStream, with its own storage limit. The platform has one stream per module, plus one for control-plane work, one for broadcasts and one per dedicated lane, so a flood in one module fills only that module's stream. Inside a stream, each tenant's work sits on its own subject, which is what allows exact per-tenant backlog counts and clearing one tenant's backlog (ADR-0010) |
| Consumer | The durable reader of a stream that hands out jobs to the workers of one queue (for example the Commerce queue), tracks which job each worker holds, and gives a job back to another worker if the first one stops. Created by infrastructure-as-code, one per queue, never by the application (ADR-0010) |
| Outbox (critical-job outbox) | A safety record for **critical jobs** (payment results, fulfilment after payment, refunds in progress, access-granting and security emails): when such a job is dispatched together with a change in the tenant's data, a copy is written to the tenant's own database in the same transaction, and a relay re-sends it if the queue backend was unreachable. A queue outage therefore delays critical work but never loses it. Re-sent jobs are safe to run twice by rule (COR-36, ADR-0010) |
| Storage quota | The maximum amount of file storage (and the maximum upload size) a tenant may use, from its infrastructure profile. Uploads beyond it are refused with a clear message; reads and downloads are never blocked and nothing is deleted. Usage is metered per tenant from the first upload (COR-30; overage policy: Q51) |
| Tenant prefix / dedicated bucket | Where a tenant's files live: by default under its own prefix (`tenants/{id}/`) in the platform's shared buckets (COR-30); optionally in a **dedicated bucket** that we run (COR-34) or, if approved, a **client-owned bucket** (COR-35, Q48) |
| Central database | The one database that holds the control plane: tenant registry (including where each tenant's database lives), domains, plans, entitlements, operators, staff identities with memberships, billing, platform audit and usage metrics. It holds no tenant business data (D23, ADR-0008) |
| Tenant database | The database that holds all the data of exactly one tenant, including its customer and learner accounts. Every tenant has one from provisioning on. It carries no tenant column, and the application finds it through the central registry (D23, ADR-0008) |
| Tenant schema rollout | Running the tenant migrations across all tenant databases on every deploy, with each tenant's schema version visible in the operator console and a failure in one tenant's database isolated from the others (COR-27) |
| Database cluster | A database server (or managed instance) that hosts many tenant databases. A tenant's database can be placed in, or moved to, another cluster or region (COR-23) |
| Pool / silo | **Superseded by D23 (ADR-0008).** Formerly the default pooled model (one shared database, rows tagged with the tenant, row-level security) and the enterprise option of a dedicated database. Replaced by *central database* and *tenant database* |
| Tenant resolution | Working out which tenant a request belongs to: from the subdomain or custom domain for storefronts, and from the selected tenant plus a membership for the back office (ADR-0004) |
| Platform domain | The domain of the platform's own hosts (`admin.`, `app.`, `api.`, `www.` and the apex). It never serves a tenant subdomain. Configured per environment (COR-02, ADR-0007) |
| Storefront domain | The domain under which each tenant's storefront and learner area gets its subdomain (`<subdomain>.<storefront domain>`). Proposed as a separate registrable domain from the platform domain (ADR-0007 domain map, F-002 Q-2). Configured per environment |
| Tenant host | A host name that belongs to exactly one tenant: its subdomain on the storefront domain and, later, its custom domains (COR-02, COR-07) |
| Reserved name | A name that can never be a tenant subdomain: the platform hosts plus a maintained list of words, checked by one shared availability check used by provisioning and the self-service subdomain picker (COR-02) |
| Neutral page | The page a visitor gets on a host that belongs to no open tenant: "not found" or "temporarily unavailable", identical for every tenant and showing no tenant detail (COR-02) |
| Tenant context | The single tenant on whose behalf a unit of work runs (a request, job, queued listener, workflow step, per-tenant scheduled run or console command). A unit of work has exactly one tenant context, or none (F-001) |
| Tenant-owned data | A record that belongs to exactly one tenant for its whole life. It is stored in that tenant's database and is reachable only in that tenant's context (F-001, ADR-0008) |
| Platform-level data | A record that belongs to no tenant (for example the tenant registry, plans, staff identities or billing). It is stored in the central database (F-001, ADR-0008) |
| Fail closed | The isolation rule that work with no tenant context reaches no tenant database, so it sees no tenant-owned data and cannot store any, instead of seeing everyone's (F-001, D23) |
| Cross-tenant test | An automated test that proves a tenant-owned resource is unreachable from another tenant. Every tenant-owned table must be covered by one (F-001) |
| Custom domain | A tenant's own domain (for example shop.client.vn) pointing at the platform, with a certificate issued automatically |
| Impersonation | A support operator acting as a named tenant staff user to diagnose a problem: time-limited, read-only by default, visible, audited in both the platform and the tenant audit log, and subject to the tenant's consent setting. With platform metrics, the operator's only access to tenant data |
| Contact / Party | The single Core record for a person (and later an organisation) in a tenant. Customers, learners, CRM leads and Ticketing requesters all reference it. Staff users are not Contacts |
| Activity timeline | The chronological record of everything that happened with a Contact across all modules, written through domain events |
| Notification centre | The Core service that sends notifications for every module, with the tenant's sender identity, templates, delivery log and preferences |
| Storefront | The customer-facing website of a tenant |
| Back office | The staff-facing administration area of a tenant |
| Product | Anything sellable through Commerce. Every product has exactly one product type |
| Product type | The kind of product (physical, digital download, course, test/exam, bundle, subscription). The type decides shipping, stock, account requirements and fulfilment |
| Fulfilment | What happens to an order line after payment: a shipment for physical items, a download link for digital items, an enrollment for courses, attempts for tests |
| SKU | Identifier of a single sellable unit. A simple product has one SKU, and a product with variants has one SKU per variant |
| Variant | One combination of options (for example size M, red) of a physical product, with its own SKU, price and stock |
| Cart | The list of products a shopper intends to buy. It can mix product types |
| Order | A placed purchase. Prices are locked at the time the order is placed |
| Order line | One product in an order, with its own fulfilment status |
| Minor units | Money is stored as an integer in the currency's smallest unit (VND has no subunit in practice) |
| Payment | One attempt to collect money for an order, through a provider (gateway, COD or bank transfer). Tenants collect through their own merchant accounts |
| Tenant billing | Our company charging tenants for their subscription, behind the billing contract. Separate from the payments tenants collect from their own customers |
| COD | Cash on delivery: the carrier collects payment when the parcel is delivered |
| Refund | Money returned to the customer, in full or in part, through the gateway or recorded manually |
| E-invoice | A VAT invoice issued electronically through an authorised provider |
| Warehouse | A stock location. The MVP has one default warehouse per tenant |
| Stock on hand / reserved / available | Units physically held / held for unpaid orders / available to sell (on hand minus reserved) |
| Stock movement | A recorded change of stock with a reason (receipt, sale, reservation, release, adjustment, transfer, return) |
| Shipment | A parcel sent to the customer for the physical lines of an order |
| RMA | Return merchandise authorisation: an approved customer return request |
| Course | A learning unit made of modules and lessons. It exists without Commerce, and becomes sellable as the course product type when Commerce is entitled |
| Lesson | A unit of course content: video, text, file, live session or quiz |
| Enrollment | A learner's access to a course, created by a paid order or by staff, either lifetime or time-limited |
| Drip content | Lessons that unlock on a schedule rather than all at once |
| Learner | An end user who is enrolled in a course or entitled to test attempts |
| Question bank | Reusable questions organised by category, tag and difficulty |
| Quiz / exam | An assessment assembled from the question bank, with rules (time limit, attempts, pass mark, shuffling). It is embedded in a course or sold as a standalone test |
| Attempt | One sitting of a quiz or exam by a learner, timed on the server, with only one active attempt at a time |
| Pass mark | The minimum score needed to pass a quiz or exam |
| Certificate | A document issued on course completion or on passing an exam, with a public verification link |
| Coupon | A code that gives a discount under conditions |
| Lead / deal (CRM) | A potential customer being qualified / a sales opportunity moving through pipeline stages. Both reference Contacts |
| Consignment (TMS) | A transport job for one or more packages from a shipper to a consignee, delivered on a trip |
| Ticket (Ticketing) | A support request from a requester (a Contact), handled by agents in queues under SLAs |
| Release (MVP / R2 / R3+ / SS / Later) | The proposed delivery wave of a catalogue feature. SS (self-service) is the last planned wave, after R3; Later is an unscheduled pool |
