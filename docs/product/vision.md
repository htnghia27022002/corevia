# Product vision (draft)

> Draft. The product owner still has to approve it. The full list of candidate features is in `feature-catalog.md`, which is also waiting for approval.
>
> **Naming.** "Ecom" is now only the repository name. The product is no longer an online store, and it needs its own name before the platform domain, the marketing site and the operator console are branded (Q28 in `feature-catalog.md`). The repository can stay `ecom`.

## Goal

The product is a **multi-tenant, modular business platform** sold as SaaS. Client companies (**tenants**) subscribe to a **plan**, and the plan decides which **modules** they get. All tenants run on one platform. Each tenant has its own isolated data, domain, branding, settings, staff and end users.

The first modules are **Commerce** (storefront, catalog, orders, payments, warehouse and shipping), **CMS**, **Learning** and **Assessment**. A tenant can, for example, run a mixed shop that sells physical goods and courses with quizzes, or an academy with Learning and Assessment only and no Commerce. **CRM**, **TMS** (transport management) and **Ticketing** (helpdesk) are future modules. They plug into the same Core, so a tenant that adds them gets one view of each customer across every module.

## Approved strategic decisions

These decisions were made by the product owner. The tech-architect records them as ADRs. This document only states what they mean for the product.

| Decision | What it means for the product | ADR |
|---|---|---|
| **Multi-tenant by default, pooled.** One shared database, every tenant-owned record tagged with its tenant, and database row-level security as defence in depth. Enterprise tenants can get a dedicated database (silo). Tenant storefronts are reached by subdomain and by custom domain. This supersedes the earlier recommendation of one deployment per client. | Isolation between tenants is a product promise, tested in every feature. A new tenant is created in the operator console, not by a new deployment. The enterprise tier can be sold with a dedicated database. | ADR-0004 |
| **Modular monolith.** One codebase, one bounded context per module, modules talk only through public interfaces and domain events. A module becomes its own service only when its scale, team or release cadence diverge. | Modules can be switched on and off per tenant without breaking each other. A tenant without Commerce still has a working Learning module. | ADR-0005 |
| **Hosting.** Start on Laravel Cloud with a 12-factor design that can move to Kubernetes later. The same application runs in separate roles (storefront, back office, API, one worker per module queue, scheduler, real-time) that scale independently. | A busy storefront or a heavy exam day does not slow down back-office work, and one module's background work does not hold up another's. | ADR-0006 |

## Product principles

1. **Configuration, not customisation.** Every tenant runs the same code. Differences between tenants are plans, entitlements, settings, branding, templates and provider credentials. There are no per-client code forks. This is the price of the pooled model, and it is accepted.
2. **The plan is the switch.** A plan entitles a tenant to modules (and, inside Commerce, to the Warehouse and Shipping sub-entitlements). A module that is not entitled is invisible everywhere: storefront, back office, settings, API, reports and notifications. Within its entitlements, a tenant admin may switch optional features off.
3. **Isolation is a feature.** No tenant can see, reach or infer another tenant's data. Our own staff reach tenant data only through audited, time-limited impersonation.
4. **One Contact per person, shared by every module.** Platform Core owns a shared **Contact** (also called a Party) for each person and, later, each organisation in a tenant. A Commerce customer, a Learning learner, a CRM lead or contact and a Ticketing requester all reference the same Contact. Future modules therefore get a unified customer view instead of each keeping its own copy of the person.
5. **One activity timeline and one notification centre.** Core also owns a shared **activity timeline** per Contact, to which every module writes (order placed, enrolled, quiz passed, ticket solved, deal won), and a shared **notification centre** (channels, the tenant's sender identity, templates, delivery log and preferences). Modules publish events. They do not build their own timelines or mailers.
6. **Modules stand alone, and integrate when both are present.** Learning works without Commerce. When both are entitled, a course also becomes sellable as a product. The same pattern applies later: Shipping can delegate to TMS, and Ticketing links to orders and enrollments.

## Actors

Actors sit at four levels. The roles matrix (to be written) is split the same way into **platform roles** and **tenant roles**.

### 1. Platform operator (our company)
- **Platform operator** (super-admin): our staff in the **operator console**, which is separate from every tenant's back office. Creates tenants, assigns plans and entitlements, manages the tenant lifecycle (trial, suspension, deletion) and, from R2, tenant billing.
- Later, platform roles split into **super-admin**, **support** (may impersonate a tenant user, with an audit trail) and **billing**.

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

**Identity (proposed, ADR-0004, Q33).** One identity store. Tenant staff and platform operators are platform-level identities with **memberships** in tenants, so one staff login can serve several tenants. Customers and learners are scoped to one tenant: the same email used with two tenants means two separate accounts.

The MVP has the platform operator (one role), tenant admins, guests, customers and learners. Tenant staff roles come with roles and permissions in R2 (PLT-07). Platform roles come in R2 (COR-12).

## Module map

| Module | Contents | Availability | Catalogue domains |
|---|---|---|---|
| **Platform Core** | Tenants, plans and entitlements, domains, operator console, tenant settings and branding, back-office access and staff, shared Contact, activity timeline, notification centre, end-user accounts, audit, exports, public API and webhooks | Always on for every tenant | COR, PLT (tenant configuration), ADM, CUS, RPT-01, INT-06 |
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

## Domains (proposed, not approved)

| Domain | Prefix | Module | Summary | Relevant Laravel Go capabilities |
|---|---|---|---|---|
| Platform Core (SaaS) | COR | Core | Tenants, tenant resolution and domains, plans and entitlements, operator console, lifecycle and billing of tenants, impersonation, shared Contact, activity timeline, notification centre, public API and webhooks, tenant export and deletion, rate limiting | middleware, auth, database, queues, events, mail |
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
| Operator console | The platform operator's own application area, on the platform's domain, separate from every tenant's back office |
| Tenant | A client company that subscribes to the platform. All of its data, users, settings and domains belong to it and are isolated from other tenants |
| Tenant admin | The owner or administrator of a tenant, with full access to that tenant's back office only |
| Tenant staff | People who work in a tenant's back office under a tenant role (content editor, accountant, instructor and so on) |
| End user | A guest, customer or learner of a tenant. End-user accounts are scoped to one tenant |
| Plan | A subscription package that defines which modules a tenant is entitled to, its usage limits and, from R2, its price |
| Module | A bounded business capability (Commerce, CMS, Learning, Assessment, and later CRM, TMS, Ticketing) that can be entitled per tenant. Platform Core is always on |
| Sub-module / sub-entitlement | A part of a module. Where a plan can include or leave it out, it is a sub-entitlement of that module (Warehouse and Shipping in Commerce, ADR-0005), not a separate module |
| Membership | The link between a platform-level staff identity and a tenant, carrying that person's tenant role (proposed, ADR-0004) |
| Client deployment | **Superseded by ADR-0004.** Formerly "one configured instance of the platform per client", from the earlier single-tenant recommendation. Replaced by *tenant*; a dedicated database for one client survives only as the silo option inside the shared deployment |
| Module entitlement | The right of a tenant, given by its plan, to use a module or a sub-entitlement within it. A module that is not entitled is invisible everywhere for that tenant |
| Feature switch | A tenant admin's choice to turn off an optional feature (for example Blog or Reviews) within the tenant's entitlements |
| Usage limit / quota | A plan limit on usage (for example staff seats, active learners, storage) with warnings and enforcement |
| Pool (pooled tenancy) | The default model: many tenants share one database, each row tagged with its tenant, with row-level security as defence in depth |
| Silo (siloed tenancy) | The enterprise option: one tenant gets a dedicated database, running the same code and features |
| Tenant resolution | Working out which tenant a request belongs to: from the subdomain or custom domain for storefronts, and from the selected tenant plus a membership for the back office (ADR-0004) |
| Custom domain | A tenant's own domain (for example shop.client.vn) pointing at the platform, with a certificate issued automatically |
| Impersonation | A support operator acting as a named tenant user to diagnose a problem: time-limited, visible and audited |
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
| Tenant billing | Our company charging tenants for their subscription. Separate from the payments tenants collect from their own customers |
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
| Release (MVP / R2 / R3+ / Later) | The proposed delivery wave of a catalogue feature |
