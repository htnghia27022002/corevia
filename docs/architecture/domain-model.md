# Domain model and bounded contexts

- Status: draft (living document, owned by the tech-architect)
- Date: 2026-12-03
- Based on: ADR-0004 (tenancy: resolution and context propagation), ADR-0005 (modules), ADR-0006 (deployment), ADR-0007 (control plane and house tenant, accepted), ADR-0008 (central database and one database per tenant, accepted). §3.5 follows ADR-0009 (per-tenant workers, queues and storage, accepted 2026-12-03).
- Related: `roles-and-permissions.md`, `state-machines.md`, `docs/product/feature-catalog.md`

This document fixes **who owns what**: which module owns each entity, which table prefix it uses, which database it lives in (central or tenant, ADR-0008), and how modules refer to each other. Feature architecture documents refine the columns. They must not move an entity to another owner without changing this document first.

## 1. Conventions

| Mark | Meaning |
|---|---|
| **T** | Tenant database. The table exists in every tenant database, is created by the tenant migration set, and has **no `tenant_id` column**. Unique constraints and indexes are per database, for example `unique (sku)` (ADR-0008 §1, §3.5). |
| **P** | Central database (platform-level). The table is created by the central migration set and is on the central allow-list, with the reason in its migration. It carries `tenant_id` where it describes a tenant. |
| **→ X (ID)** | A reference by ID to an entity owned by another module. There is no foreign key (ADR-0005 §5). The value is checked through X's `contract` package when it is written, and kept in sync through X's events. |
| **FK** | A real foreign key. It is allowed only inside one database: inside a module, or from a module to tenant-database `core_*` tables and the tenant database's `users` (end users). A reference from a tenant table to central data (a staff user, a plan, an impersonation grant) is a plain ID without a foreign key. |
| *(A-n)* | An assumption, listed in §10. |

- Money is `bigint` in minor units, next to a `currency char(3)` column wherever an amount can be stored (D10, Q1: one currency per tenant).
- Percentages and pass marks are integers in basis points (`pass_mark_bp = 7000` means 70 %).
- Every status column is a `string` checked against a Go enum in the model file. The transitions are in `state-machines.md`.
- Event names are written `<module>.<Event>`. The type lives in `modules/<module>/events` (or in Core's `events/` for Core). Every event carries `TenantID` and IDs, never models (ADR-0005 §5). Record IDs repeat across tenant databases, so an ID is meaningful only with its `TenantID` (ADR-0008 §4).
- Release tags (MVP, R2, R3+) follow the catalogue. An entity tagged R2 is not built in the MVP, but its place is fixed now.

## 2. Context map

```
                       admin.<platform-domain>              www.<platform-domain>
                       CONTROL PLANE (Core)                 = house tenant's CMS (ADR-0007)
                       registry · plans · lifecycle
                       usage · impersonation · billing
                                  │ platform tables (P)
┌─────────────────────────────────▼────────────────────────────────────────────────────────┐
│ PLATFORM CORE  (root packages; central core_* + staff users, tenant-DB core_* + end users) │
│  Tenancy: tenants, domains, plans, entitlements ·  Identity: users, memberships, invites  │
│  Contact/Party · activity timeline · notifications · files · settings · audit             │
│  API keys · webhooks · usage meters                                                       │
└──────▲──────────────▲──────────────────▲───────────────────▲─────────────────────────────┘
       │ contracts    │                  │                   │   modules import Core;
       │ (Core API)   │                  │                   │   Core never imports modules
┌──────┴──────┐ ┌─────┴─────┐  ┌─────────┴────────┐  ┌───────┴────────┐
│ COMMERCE    │ │ CMS       │  │ LEARNING         │  │ ASSESSMENT     │
│ catalog     │ │ pages     │  │ courses          │  │ question bank  │
│ carts       │ │ menus     │  │ sections/lessons │  │ quizzes        │
│ orders      │ │ banners   │  │ enrollments      │  │ attempts       │
│ payments    │ │ blog, SEO │  │ progress         │  │ grading        │
│ inventory*  │ │           │  │ certificates     │  │ attempt grants │
│ shipping*   │ │           │  │                  │  │                │
└──┬───┬───┬──┘ └──┬────┬───┘  └──┬──────────▲────┘  └──▲──────┬──────┘
   │   │   └───────┼────┼─────────┼──────────┼──────────┘      │
   │   │ contract  │    │contract │contract  │ events          │ events
   │   └──────────►│    └────────►│─────────►│(AttemptGraded)◄─┘
   │  (course/quiz summaries,     │ StartAttempt
   │   ownership checks)          │
   │                              │
   └── events: OrderPaid, OrderLineRefunded ──► Learning, Assessment listeners
       Learning/Assessment events: EnrollmentCreated, AttemptsGranted ──► Commerce listener

   * Warehouse and Shipping are sub-entitlements of Commerce (commerce.warehouse, commerce.shipping)

FUTURE (sketch, §8):  TICKETING ──contract──► Commerce, Learning, Assessment (read links)
                      CRM ───────contract──► Commerce, Learning (read) · events from all
                      TMS ◄──events──► Commerce (ShipmentRequested / ConsignmentDelivered)
```

### 2.1 Proposed module dependency DAG

ADR-0005 §5 asks for a declared DAG of `contract` calls. This document proposes the following edges for `tests/architecture/boundaries_test.go` (each one is a reviewed decision):

| From | To | Why (contract calls) | Catalogue |
|---|---|---|---|
| every module | Core | Contacts, files, timeline, audit, notifications, settings, usage meters | ADR-0005 §6 |
| `commerce` | `learning` | Course summary for the product page (SF-03). "Already owns this course" check in the cart (SF-04). Validating the course linked to a course product (LRN-05). | SF-03, SF-04, LRN-05 |
| `commerce` | `assessment` | Test summary and attempt-grant check for standalone paid tests | ASM-13 (R2) |
| `cms` | `commerce` | Menu and banner link pickers, and URL resolution for categories and products | CMS-03 |
| `cms` | `learning` | Menu link pickers and URL resolution for courses | CMS-03 |
| `learning` | `assessment` | Embedding a quiz as a lesson. Starting an attempt from the course player. Reading a learner's best result. | ASM-07, ASM-08, LRN-06 |
| `ticketing` | `commerce`, `learning`, `assessment` | Read-only summaries for ticket links (R3+) | TKT-05 |
| `crm` | `commerce`, `learning` | Read-only summaries for the 360° view. Creating an order or seats from a won deal (Later). | CRM-08 |

Reverse directions use events only. Because `learning → assessment` is an edge, **Assessment never calls Learning**: the course player starts attempts through `assessment/contract.StartAttempt`, and Assessment reports results through `assessment.AttemptGraded`. The graph above has no cycle.

## 3. Platform Core

### 3.1 Tenancy, plans and entitlements (control plane)

| Entity (table) | T/P | Key fields | Relationships | Release, catalogue |
|---|---|---|---|---|
| Tenant (`core_tenants`) | P | `id`, `slug` (unique, used for the subdomain and `/t/{tenant}`), `name`, `status` (`pending_verification`, `pending_approval`, `pending_payment`, `provisioning`, `trial`, `active`, `past_due`, `suspended`, `cancelled`, `purged`; ADR-0007 §5.2), `status_reason`, `provisioning_key` (unique, the `ProvisionTenant` idempotency key), `provisioning_step` (`creating_database`, `migrating`, `seeding`, `failed`, null; ADR-0008 §6.1), `rollout_cohort` (`canary`/`rest`, ADR-0008 §5.2), `trial_ends_at`, `grace_ends_at`, `purge_after`, `plan_id`, `is_house` (bool, ADR-0007), `billing_mode` (`manual`/`provider`), `impersonation_policy`, `created_at` | FK `core_plans`. Has one tenant database row. Has many domains, entitlements, memberships | MVP: COR-01, COR-05. Lifecycle fields: COR-08 (R2). The columns and the full enum are added in the MVP, but the MVP only sets `provisioning`, `active` and `suspended` |
| Tenant status history (`core_tenant_status_history`) | P | `tenant_id`, `from`, `to`, `reason`, `actor` (`operator:<id>`, `system`, `billing`), `occurred_at` | FK `core_tenants` | R2, COR-08 |
| Tenant database (`core_tenant_databases`) | P | `tenant_id` (unique), `cluster_id`, `database` (`t_<tenant id>`), `role` (`t_<tenant id>_app`), `secret_ref` (`derived:v<n>` or `sm:<path>`; never a password), `status` (`creating`, `ready`, `restoring`, `dropping`, `dropped`), `schema_version`, `schema_status` (`current`, `behind`, `failed`), `schema_error`, `migrated_at` | FK `core_tenants`, `core_db_clusters`. Where the tenant's data lives (ADR-0008 §2.1) | MVP: COR-01 (F-001), COR-05 |
| Database cluster (`core_db_clusters`) | P | `name` (unique), `host`, `port`, `pooler_host`, `pooler_port`, `read_hosts`, `region`, `accepting_new`, `max_databases`, `dedicated_tenant_id` (nullable), `admin_secret_ref` | Has many tenant databases. Sharding by registry (ADR-0008 §7.3) | MVP: one cluster. Dedicated placement: COR-23 |
| Tenant migration run (`core_tenant_migration_runs`) | P | `tenant_id`, `release`, `from_version`, `to_version`, `status` (`running`, `succeeded`, `failed`), `error`, `started_at`, `finished_at` | FK `core_tenants`. Written by `tenants:migrate` (ADR-0008 §5.2) | MVP: COR-27 (F-001 US-24) |
| Tenant domain (`core_tenant_domains`) | P | `host` (unique, lowercase), `tenant_id`, `kind` (`subdomain`/`custom`), `is_primary`, `verified_at`, `tls_status` | FK `core_tenants`. One primary per tenant (partial unique index) | Custom hosts only: COR-07 (R2). Subdomains are not stored here: a tenant's subdomain is its `core_tenants.slug`, resolved on `<slug>.<storefront domain>` (COR-02, ADR-0011 §2) |
| Plan (`core_plans`) | P | `code` (unique), `name`, `is_internal` (the house plan), `limits jsonb` (default quota values). Public-facing fields from the MVP (ADR-0007 §5.3): `is_public`, `display_name`, `description`, `price_minor`, `currency`, `billing_period`, `trial_days` and `sort_order`. The price fields are nullable while billing is manual. | Has many plan entitlements | MVP: COR-04 (prices unused, D14). Read by the public pricing page in SS (SIGN-01) |
| Plan entitlement (`core_plan_modules`) | P | `plan_id`, `module` (`commerce`, `commerce.warehouse`, `commerce.shipping`, `cms`, `learning`, `assessment`, later `crm`, `tms`, `ticketing`) | unique (`plan_id`, `module`) | MVP: COR-04 |
| Tenant entitlement (`core_tenant_modules`) | P | `tenant_id`, `module`, `enabled_at`, `ready_at` (module seeding done, ADR-0007), `plan_limits jsonb` (overrides) | unique (`tenant_id`, `module`). Copied from the plan when the plan changes, and overridable by the operator | MVP: COR-04, COR-05 (ADR-0005 §7) |
| Usage meter (`core_tenant_usage`) | P | `tenant_id`, `meter` (`gmv_minor`, `orders`, `active_learners`, `storage_bytes`, `staff_seats`, `emails`…), `period` (day), `value bigint` | unique (`tenant_id`, `meter`, `period`) | R2: COR-09, COR-20. ADR-0007 §4(a) |
| Impersonation grant (`core_impersonation_grants`) | P | `operator_user_id`, `tenant_id`, `target_user_id`, `reason`, `scope` (`read`/`write`), `status` (`requested`, `approved`, `rejected`, `active`, `ended`, `expired`), `approved_by`, `expires_at`, `consumed_at`, `ended_at` | FK `users`, `core_tenants` | R2: COR-13 |
| Platform audit (`core_platform_audit`) | P | `actor_user_id`, `action`, `tenant_id` (nullable), `target`, `ip`, `user_agent`, `data jsonb`, `occurred_at` | Append-only | MVP (with COR-03, A-1) |
| Reserved slug (`core_reserved_slugs`) | P | `slug` (unique), `reason` | Checked by the shared availability check `tenancy.CheckName` (format, reserved, taken), used by `tenants:create` and `tenants:demo`, then the console and `ProvisionTenant` (COR-05) and signup (SIGN-05). `reason` is `platform_host`, `future_feature`, `brand` or `abuse`. | MVP: COR-02. ADR-0007 §5.6, ADR-0011 |
| Signup (`core_signups`) | P | `tenant_id` (the pending `core_tenants` row; set to null when an expired or rejected row is deleted), `email`, `plan_id`, `billing_period`, `verification_token_hash`, `verified_at`, `approved_at`, `rejected_at`, `decided_by`, `paid_at`, `ip`, `risk_flags jsonb` | The audit trail of a signup. The registry row itself is the `core_tenants` row in `pending_verification`, `pending_approval` or `pending_payment` (SIGN-02). | SS: SIGN-02 to SIGN-12. ADR-0007 §5.1, §5.6 |
| Subscription (`core_subscriptions`) | P | `tenant_id`, `plan_id`, `status`, `current_period_end`, `provider`, `provider_ref` | unique (`provider`, `provider_ref`) | R2: COR-10 |
| Billing event (`core_billing_events`) | P | `provider`, `provider_event_id`, `type` (normalised: `SubscriptionActivated`, `InvoicePaid`, `PaymentFailed`, `SubscriptionCancelled`), `tenant_id`, `payload jsonb`, `processed_at` | unique (`provider`, `provider_event_id`) for idempotency | R2: COR-11 |

Why these are in the central database: they are read **before** a tenant context exists (host resolution, membership check, entitlement middleware), they are written by the control plane, and they hold no tenant-customer data (ADR-0008 §1.1). Tenant code reaches them only through Core contracts (ADR-0008 §3.4).

**Entitlement keys** are strings, `module` or `module.sub`. A sub-entitlement implies its module. `RequireModule{Module: "commerce.shipping"}` answers `404` when the tenant has `commerce` without `commerce.shipping`.

### 3.2 Identity: users, memberships and operators (D17, Q33)

The framework allows one `auth.Session` middleware for one user type (`authentication.md#the-session-middleware`). D17 therefore keeps one `User` model with three kinds of identity, stored in **two places** (ADR-0008 §3.3): operators and staff in the central database, end users in their tenant's database. Both tables are named `users` and map to the same model; the database bound to the context decides which one a query reads.

| Entity (table) | T/P | Key fields | Relationships | Release |
|---|---|---|---|---|
| Operator or staff user (`users` in the central database, framework-named, owned by Core) | P | `id`, `kind` (`operator`, `staff`), `name`, `email`, `password` (`json:"-"`), `remember_token` (`json:"-"`), `platform_role` (operators only), `two_factor_secret` and `two_factor_recovery_codes` (`crypt.Encrypted`, `json:"-"`), `email_verified_at`, `deactivated_at` | Unique indexes: `unique (email) where kind = 'operator'`, `unique (email) where kind = 'staff'` | MVP |
| End user (`users` in each tenant database) | T | `id`, `kind` (always `end_user`), `contact_id` (FK `core_contacts`), `name`, `email`, `password` (`json:"-"`), `remember_token` (`json:"-"`), `email_verified_at`, `deactivated_at` | `unique (email)`: one account per email per tenant (D17, Q33(a)) | MVP |
| Membership (`core_memberships`) | P | `tenant_id`, `user_id` (a central `staff` user), `role` (MVP: `owner` or `admin`; R2: the roles in `roles-and-permissions.md`), `status` (`invited`, `active`, `deactivated`), `invited_by`, `joined_at` | unique (`tenant_id`, `user_id`). One `owner` per tenant (partial unique index). Checked by `tenancy.Scope` before the tenant database is bound | MVP: ADM-01. Roles: PLT-07 (R2) |
| Staff invitation (`core_invitations`) | P | `tenant_id`, `email`, `role`, `token_hash` (unique), `expires_at`, `accepted_at` | The accept URL contains the tenant (`/t/{tenant}/invitations/{token}`) (A-3). Accepting creates a membership | MVP: COR-05 (first admin) |
| End-user invitation (`core_end_user_invitations`) | T | `email`, `contact_id`, `token_hash` (unique), `expires_at`, `accepted_at` | Read on the tenant's storefront host, inside its database (A-3) | MVP: LRN-07a (learner) |

Rules:
- **`users` is dual-homed** (F-001 architecture D-6 and C-9, approved by the product owner on 2026-12-03). The table exists in the central database and in every tenant database, and it is one of the two dual-homed names on the schema guard's reasoned list (`migrations.DualHomed`, with `migrations`).
  - **Identical columns in both databases.** One `User` model maps both tables, so they never drift: a column added to one is added to the other in the same change. A column that applies to only one kind (for example `platform_role`, or `contact_id` for end users) is nullable in both tables and checked `null` where it does not apply. The "Key fields" in the two rows above show which columns each kind uses; each table carries all of them. The schema guard fails when the two tables' columns differ.
  - **Check constraints on `kind`:** `users_kind_check` is `kind in ('operator','staff')` in the central database and `kind = 'end_user'` in tenant databases.
  - **Central rows are operators and staff; tenant rows are end users.** No other placement is possible.
  - **A read without a tenant returns central rows only.** A query on `users` with no tenant database bound goes to the central database and returns operator or staff rows, which are central data. It never returns end users. This is the one exception to "a no-tenant read of a tenant table fails with relation does not exist" (ADR-0008 §3.5): for `users` the read succeeds but cannot reach tenant data, so "no tenant context, no tenant data" still holds (F-001 C-9).
- **Operators** (`kind = 'operator'`) sign in only on `admin.`. They have no memberships, and they enter a tenant only through impersonation (ADR-0007 §4).
- **Staff** (`kind = 'staff'`) are central identities. They reach a tenant only through an `active` membership. One staff login can serve several tenants (Q33(b)).
- **End users** belong to one tenant and exist only in its database. The same email in two tenants means two accounts in two databases (Q33(a)). A staff member who is also a customer of the same tenant has two logins (Q33(c)).
- Staff users are **not** Contacts (glossary). End users always are: `users.contact_id` is set when the account is created (COR-06, CUS-01).
- Tenant tables that name a staff user (`author_user_id`, `actor_user_id`, `granted_by`, …) store the central user ID without a foreign key, and read names through a Core contract. They never query the tenant database's `users` for staff.
- The custom `Users` provider (`authentication.md#finding-users-yourself`) restricts `FindForLogin` to the kind of the surface, and `Find` excludes deactivated users. On storefront hosts the tenant database is bound before `auth.Session` runs (ADR-0008 §2.3, verification B1), so the provider reads that tenant's end users. A route middleware checks the session's `realm` marker (`central` or `tenant:<id>`) against the resolved surface and tenant, because user IDs repeat across databases (ADR-0008 §3.3).

### 3.3 Contact / Party

| Entity (table) | T/P | Key fields | Relationships | Release |
|---|---|---|---|---|
| Contact (`core_contacts`) | T | `kind` (`person`; `organisation` from CRM-02), `display_name`, `email` (normalised, nullable), `phone` (nullable), `locale`, `merged_into_id` (COR-17), `external_refs jsonb` (for example `platform_tenant_id` in the house tenant, ADR-0007), `created_by_module` | unique (`email`) where `email is not null and merged_into_id is null` (COR-06 matches by email within the tenant) | MVP: COR-06 |
| Contact address (`core_contact_addresses`) | T | `contact_id`, `label`, `recipient`, `phone`, `line1`, `ward`, `province`, `country`, `is_default` | FK `core_contacts` | R2: CUS-02. The MVP keeps the address only as a snapshot on the order (Q14) |
| Contact relationship (`core_contact_relationships`) | T | `person_id`, `organisation_id`, `role` | FK `core_contacts` twice | R3+: CRM-02, CUS-06 |
| Consent (`core_contact_consents`) | T | `contact_id`, `purpose` (`marketing`, `terms`), `granted`, `source`, `recorded_at` | Append-only | R2/R3+: ADM-10, CUS-11 |

The Core contract (Core functions that modules call) offers `FindOrCreateContact(ctx, email, name)`, `Contact(ctx, id)` (returns a DTO) and `MergeContacts` (COR-17, R2, which dispatches `core.ContactsMerged{SurvivorID, MergedID}` so that every module re-points its `contact_id` values).

Modules keep only **role data** keyed by `contact_id`, never a copy of name, email or phone (ADR-0005 §6):
- `commerce_customers(contact_id, ...)`
- `learning_learners(contact_id, ...)`
- later `crm_leads(contact_id, ...)` and `ticketing_requesters(contact_id, ...)`.

### 3.4 Activity timeline, notifications, files, settings, audit, API keys and webhooks

| Entity (table) | T/P | Key fields | Written by | Release |
|---|---|---|---|---|
| Activity (`core_activities`) | T | `contact_id`, `module`, `type` (`commerce.order_placed`, `learning.enrolled`…), `subject_type`, `subject_id`, `summary`, `data jsonb`, `occurred_at`, `dedupe_key` | Module listeners through the Core contract `RecordActivity`. Idempotent through unique (`dedupe_key`) | R2: COR-18 |
| Notification template (`core_notification_templates`) | T | `event_key`, `channel`, `locale`, `subject`, `body` | Tenant admins. Defaults ship in code | R2/R3+: COR-19, ADM-07 |
| Notification delivery (`core_notification_deliveries`) | T | `contact_id` or `user_id`, `event_key`, `channel`, `status`, `provider_ref`, `dedupe_key`, `sent_at` | The Core notification service. Unique (`dedupe_key`) makes "exactly one email per paid order" (ADM-04) enforceable | MVP (a minimal version, for ADM-04), COR-19 (R2) |
| Notification preference (`core_notification_preferences`) | T | `contact_id`, `event_key`, `channel`, `enabled` | End users | R2: COR-19 |
| File (`core_files`) | T | `disk`, `path` (`tenants/{id}/...`), `owner_module`, `visibility` (`public`/`private`), `mime`, `size_bytes`, `checksum` | Modules through the Core contract `StoreFile` | MVP (CAT-03, LRN-02) |
| Tenant settings (`core_tenant_settings`) | T | One row per tenant: `business_name`, `legal_info jsonb`, `currency`, `default_locale`, `enabled_locales`, `timezone`, `tax_mode`, `branding jsonb` (logo `file_id`, colours, fonts) | Tenant admins. Defaults at provisioning | MVP: PLT-02, PLT-03, PLT-05 |
| Module settings | T | Each module keeps its own settings table (for example `commerce_settings`: order number format, reservation timeout, flat shipping fee) | The module | MVP |
| Tenant audit log (`core_audit_log`) | T | `actor_user_id`, `impersonation_grant_id` (nullable), `module`, `action`, `subject_type`, `subject_id`, `changes jsonb`, `ip`, `occurred_at` | Modules and Core through the Core contract `Audit` | R2: ADM-03 (A-1) |
| API key (`core_api_keys`) | T | `name`, `token_hash` (SHA-256, `authentication.md#stateless-authentication`), `scopes`, `created_by_user_id`, `last_used_at`, `revoked_at` | Tenant admins | R3+: COR-21 |
| Webhook endpoint (`core_webhook_endpoints`) | T | `url`, `secret` (`crypt.Encrypted`), `events` (list), `active` | Tenant admins | R3+: COR-22 |
| Webhook delivery (`core_webhook_deliveries`) | T | `endpoint_id`, `event_key`, `event_id`, `attempt`, `status`, `response_code`, `next_attempt_at` | A Core job, from a Core listener for each public event | R3+: COR-22 |

Core events (in Core's `events/` package):
- `core.TenantProvisioned{TenantID, Modules}`
- `core.TenantPlanChanged{TenantID, Added, Removed}`
- `core.TenantStatusChanged{TenantID, From, To}`
- `core.ContactCreated{TenantID, ContactID}`
- `core.ContactsMerged{TenantID, SurvivorID, MergedID}`
- `core.MembershipChanged{TenantID, UserID, Role}`

Modules may listen to them, since modules import Core.

### 3.5 Tenant infrastructure profile, queues and storage (control plane) — ADR-0009 (accepted 2026-12-03)

These tables are added by ADR-0009 (accepted 2026-12-03; this section was first recorded as proposed the same day). Plan numbers, dedicated lanes as a plan feature and the overage policy still wait on Q47, Q49 and Q51; each table ships with its catalogue item (COR-28 to COR-34). All are central (P): they hold configuration and aggregates about tenants, never tenant business data, job payloads or file contents.

| Entity (table) | T/P | Key fields | Relationships | Release, catalogue |
|---|---|---|---|---|
| Plan infrastructure defaults (`core_plan_infra`) | P | `plan_id` (unique), per-module job concurrency, total job concurrency, jobs per minute, soft and hard backlog, maximum job timeout, maximum `RetryFor` and `MaxErrors`, unfinished workflow runs, breaker thresholds, storage location kind, storage quota (bytes, objects), maximum file size, allowed file types, storage writes per minute, schedule limits, database statement timeout, `version` | FK `core_plans`. Business quotas stay in `core_plans.limits` | MVP: COR-28 |
| Tenant infrastructure overrides (`core_tenant_infra`) | P | `tenant_id` (unique), one nullable override column per plan limit, `module_overrides jsonb`, `override_reason`, `override_expires_at`, `storage_location_id`, `storage_move_state` (`stable`, `copying`, `verifying`, `switched`, `cleanup`), `storage_move_from_id`, `version` | FK `core_tenants`, `core_storage_locations`. Created by `ProvisionTenant` | MVP: COR-28. Storage moves: COR-34 (R3) |
| Queue lane (`core_queue_lanes`) | P | `name` (unique: `shared`, `p<n>`, `t<tenant id>`), `kind` (`shared`, `pooled`, `dedicated`), `modules`, `status` (`provisioning`, `active`, `draining`, `retired`), `deployment_ref`, `max_tenants`, `last_heartbeat_at` | Has many lane assignments | `shared` row: MVP (COR-29). Others: COR-33 (R3) |
| Tenant lane assignment (`core_tenant_lanes`) | P | `tenant_id`, `module` (unique together), `lane_id`, `previous_lane_id`, `state` (`active`, `moving`), `switched_at`, `drained_at` | FK `core_tenants`, `core_queue_lanes`. No row = shared lane | R3: COR-33 |
| Tenant queue state (`core_tenant_queue_states`) | P | `tenant_id`, `scope` (a module or `database`; unique together), `state` (`closed`, `open`, `half_open`, `paused`), `reason`, `opened_at`, `retry_at`, `trip_count`, `last_error_code`, `changed_by`, `version` | FK `core_tenants`. Transitions: `state-machines.md` §9.1 | MVP: COR-29 |
| Failed job index (`core_failed_jobs`) | P | `job_id` (unique), `tenant_id` (nullable), `module`, `lane`, `job_name`, `connection`, `queue`, `error_code`, `critical`, `idempotent_retry`, `quarantined`, `failed_at`, `retried_at`, `retried_by`, `forgotten_at`, `forgotten_by` | Points by job ID to the framework's central `failed_jobs` row. Never stores the payload or the error text. Index (`tenant_id`, `failed_at`) | R2: COR-31 |
| Tenant queue metrics (`core_tenant_queue_metrics`) | P | `tenant_id`, `module`, `lane`, `bucket_start` (5 minutes; unique together), `dispatched`, `started`, `succeeded`, `failed`, `released`, `spilled`, `delayed`, `duration_ms_sum`, `duration_ms_max`, `db_acquire_errors` | Pushed by workers. Kept 14 days; daily totals go to `core_tenant_usage` | R2: COR-32 |
| Storage location (`core_storage_locations`) | P | `name` (unique), `kind` (`shared`, `dedicated`; `byo` only with COR-35), `private_disk`, `public_disk`, `bucket`, `region`, `cdn_url`, `credentials_ref` (never a secret), `dedicated_tenant_id`, `status` (`active`, `degraded`, `read_only`, `retired`), `accepting_new` | Each location is a configured disk pair | Shared: MVP (COR-30). Dedicated: COR-34 (R3) |
| Tenant storage usage (`core_tenant_storage`) | P | `tenant_id` (unique), `bytes_used`, `objects_used`, `bytes_reserved`, `reconciled_at`, `drift_bytes` | FK `core_tenants`. Fast quota counter; the ledger is `core_files` in the tenant database, recounted nightly | MVP: COR-30 |

- New usage meters in `core_tenant_usage`: `storage_bytes`, `storage_objects`, `jobs_processed`, `jobs_failed` (COR-26).
- `core_files` (§3.4) keeps `path` = the full key `tenants/{id}/...` in every location. Under ADR-0009 its `disk` column holds the logical disk (`private` or `public`), and the bucket comes from the tenant's storage location, so moving a tenant between buckets rewrites no rows.
- Under ADR-0009, `core_platform_audit` also records system transitions of tenant queue states, with `actor_user_id` null and `action` such as `queue.breaker.opened`.
- Core event (ADR-0009): `core.TenantQueueTripped{TenantID, Scope, Reason}`, for operator alerts only.

## 4. Commerce (`commerce_*`, entitlement `commerce`, sub-entitlements `commerce.warehouse`, `commerce.shipping`)

All Commerce tables are **T**.

### 4.1 Catalog and product types

| Entity (table) | Key fields | Relationships, cross-module refs | Catalogue |
|---|---|---|---|
| Product (`commerce_products`) | `type` (`physical`, `course`, `test`, `digital`, `bundle`, `subscription`), `status` (`draft`, `published`, `archived`), `name`, `slug`, `description`, `sku`, `price_minor`, `currency`, `compare_at_minor` (R2), SEO fields (CMS-05), physical fields (`weight_g`, dimensions), `fulfilment_ref` (→ Learning course ID for `course`, → Assessment quiz ID for `test`) | unique (`sku`), unique (`slug`). `fulfilment_ref` is checked through `learning/contract` or `assessment/contract` when it is saved | CAT-01, PLT-15, PLT-16, LRN-05, ASM-13 |
| Product type rules (code, not a table) | For each type: `needs_shipping`, `needs_stock`, `needs_account`, `max_quantity` (1 for course and test), the fulfilment step, and the required entitlement (`course` needs `learning`; `test` needs `assessment`) | The allowed types for a tenant are the types whose entitlements the tenant has (PLT-15) | PLT-15 |
| Category (`commerce_categories`) | `parent_id`, `name`, `slug`, `position` | FK self. unique (`slug`) | CAT-02 |
| Product category (`commerce_product_categories`) | `product_id`, `category_id`, `position` | Pivot | CAT-02 |
| Product image (`commerce_product_images`) | `product_id`, `file_id` (FK `core_files`), `alt`, `position`, `is_main` | | CAT-03 |
| Variant (`commerce_variants`) | `product_id`, `sku`, `options jsonb`, `price_minor` | R2. In the MVP, a simple product is its own SKU (D4) | CAT-04 |
| Review (`commerce_reviews`) | `product_id`, `contact_id` (→ Core), `rating`, `body`, `status` | R2. Verified buyers come from orders. Verified learners are checked through `learning/contract` | CAT-11 |

### 4.2 Customers, carts and orders

| Entity (table) | Key fields | Relationships, cross-module refs | Catalogue |
|---|---|---|---|
| Customer (`commerce_customers`) | `contact_id` (FK `core_contacts`), `first_order_at`, `orders_count`, `total_spent_minor` | Role data only. unique (`contact_id`) | CUS-01, COR-06 |
| Cart (`commerce_carts`) | `user_id` (nullable for guests), `session_key` (guest), `currency`, `updated_at` | One open cart per user: unique (`user_id`) where open | SF-04 |
| Cart line (`commerce_cart_lines`) | `cart_id`, `product_id`, `quantity` | unique (`cart_id`, `product_id`). Courses: quantity 1, and not added when `learning/contract.HasAccess(contact, course)` is true | SF-04 |
| Order (`commerce_orders`) | `number` (tenant format, PLT-02), `contact_id`, `user_id`, `status`, `payment_status`, `currency`, `subtotal_minor`, `shipping_minor`, `discount_minor`, `tax_minor`, `total_minor`, `shipping_address jsonb` (snapshot), `checkout_key` (idempotency), `placed_at`, `expires_at` (unpaid timeout), `cancelled_reason` | unique (`number`), unique (`checkout_key`). States: `state-machines.md` §2 | SF-05, ORD-01, ORD-02 |
| Order line (`commerce_order_lines`) | `order_id`, `product_id`, `product_type`, `name` and `sku` (snapshot), `unit_price_minor`, `quantity`, `line_total_minor`, `fulfilment_status`, `fulfilment_ref` (→ course or quiz ID, a snapshot of the product's ref), `fulfilled_ref` (→ enrollment ID or attempt-grant ID, set by the listener) | FK `commerce_orders` | SF-05, ORD-02, LRN-05 |
| Order status history (`commerce_order_events`) | `order_id`, `order_line_id` (nullable), `from`, `to`, `actor`, `reason`, `occurred_at` | Append-only | ORD-02, ORD-04 |

### 4.3 Payments and refunds

| Entity (table) | Key fields | Relationships | Catalogue |
|---|---|---|---|
| Payment provider config (`commerce_payment_providers`) | `provider`, `mode` (`sandbox`/`live`), `credentials` (`crypt.Encrypted`, never shown again), `enabled_methods` | unique (`provider`). The tenant's own merchant account (D20) | PLT-09 |
| Payment (`commerce_payments`) | `order_id`, `provider`, `method`, `amount_minor`, `currency`, `status`, `provider_ref` (the gateway's transaction ID), `idempotency_key`, `expires_at`, `captured_at` | unique (`provider`, `provider_ref`), unique (`idempotency_key`). States: `state-machines.md` §3 | PAY-01, PAY-02 |
| Payment event (`commerce_payment_events`) | `payment_id` (nullable until matched), `provider`, `provider_event_id`, `type`, `payload jsonb`, `signature_valid`, `received_at`, `processed_at` | **unique (`provider`, `provider_event_id`)**: the webhook de-duplication key | PAY-02, PAY-07 |
| Refund (`commerce_refunds`) | `payment_id`, `order_line_id` (nullable), `amount_minor`, `status`, `provider_ref`, `reason`, `idempotency_key` | unique (`idempotency_key`) | PAY-06 (R2) |

### 4.4 Inventory (sub-entitlement `commerce.warehouse`) and shipping (`commerce.shipping`)

| Entity (table) | Key fields | Relationships | Catalogue |
|---|---|---|---|
| Warehouse (`commerce_warehouses`) | `name`, `is_default` | One default per tenant database in the MVP (D4) | INV-01, INV-04 |
| Stock level (`commerce_stock_levels`) | `warehouse_id`, `product_id` (later `variant_id`), `on_hand`, `reserved` | unique (`warehouse_id`, `product_id`). `available = on_hand - reserved`. Check constraint: `reserved >= 0`, `on_hand >= reserved` | INV-01 |
| Stock movement (`commerce_stock_movements`) | `warehouse_id`, `product_id`, `kind` (`receipt`, `adjustment`, `reservation`, `release`, `sale`, `return`, `transfer`), `quantity` (signed), `on_hand_after`, `reserved_after`, `reference_type`, `reference_id`, `reason`, `actor` | Append-only. Every change to a stock level writes one movement in the same transaction | INV-02 |
| Stock reservation (`commerce_stock_reservations`) | `order_line_id`, `warehouse_id`, `product_id`, `quantity`, `status` (`active`, `committed`, `released`, `expired`), `expires_at` | unique (`order_line_id`). States: `state-machines.md` §4 | INV-03 |
| Shipping settings (in `commerce_settings`) | `flat_fee_minor`, `free_threshold_minor` | | SHP-01 |
| Shipment (`commerce_shipments`) | `order_id`, `status`, `carrier`, `tracking_number`, `shipped_at`, `delivered_at` | States: `state-machines.md` §5 | ORD-02 (MVP, manual), SHP-04, SHP-05 (R2) |
| Shipment line (`commerce_shipment_lines`) | `shipment_id`, `order_line_id`, `quantity` | | ORD-13 (R3+). In the MVP, one shipment covers all physical lines |

When the tenant has Commerce without `commerce.warehouse` (for example a course-only shop), physical products cannot be created (PLT-15 offers only the entitled types). *(A-4)*

### 4.5 Commerce events

| Event | Published when | Payload (besides `TenantID`) |
|---|---|---|
| `commerce.OrderPlaced` | Checkout commits | `OrderID`, `ContactID`, `TotalMinor`, `Currency` |
| `commerce.OrderPaid` | The payment is captured and the order moves to `paid` (exactly once, guarded by the status change) | `OrderID`, `ContactID`, `Lines[]{LineID, ProductType, FulfilmentRef, Quantity}` |
| `commerce.OrderCancelled` | The order is cancelled (unpaid timeout, staff) | `OrderID`, `Reason`, `LineIDs` |
| `commerce.OrderLineRefunded` | A refund covers a line in full (R2) | `OrderID`, `LineID`, `ProductType`, `FulfilmentRef` |
| `commerce.PaymentFailed` | A payment fails | `OrderID`, `PaymentID` |
| `commerce.ShipmentDelivered` | A shipment is delivered | `OrderID`, `ShipmentID` |
| `commerce.StockChanged` | A stock level changes (for webhooks and low-stock alerts, R2) | `ProductID`, `Available` |

Commerce consumes:
- `learning.EnrollmentCreated` and `assessment.AttemptsGranted`, whose `Source` is `order_line:<id>`: it marks the line `fulfilled` and stores `fulfilled_ref`;
- `core.ContactsMerged`: it re-points `contact_id`.

## 5. CMS (`cms_*`, entitlement `cms`)

All CMS tables are **T**.

| Entity (table) | Key fields | Relationships, cross-module refs | Catalogue |
|---|---|---|---|
| Page (`cms_pages`) | `title`, `slug`, `body` (rich text), `status`, `published_at`, SEO fields, `locale` | unique (`slug`, `locale`) | CMS-01, CMS-05 |
| Menu (`cms_menus`) | `location` (`header`, `footer`) | unique (`location`) | CMS-03 |
| Menu item (`cms_menu_items`) | `menu_id`, `parent_id`, `label`, `target_type` (`page`, `category`, `product`, `course`, `collection`, `url`), `target_id` (→ Commerce or Learning ID, or a CMS page FK), `url`, `position` | Targets in other modules are resolved through `commerce/contract` and `learning/contract`. A target whose module is not entitled, or whose record is gone, is hidden | CMS-03 |
| Banner (`cms_banners`) | `image_desktop_file_id`, `image_mobile_file_id` (FK `core_files`), `link`, `starts_at`, `ends_at`, `position` | | CMS-02 (R2) |
| Post (`cms_posts`), post category | `author_user_id`, `title`, `slug`, `body`, `published_at` | | CMS-09 (R3+) |
| Redirect (`cms_redirects`) | `from_path`, `to_path`, `code` | unique (`from_path`) | CMS-07 (R3+) |

A tenant without CMS gets a minimal branded landing and sign-in page from Core (Q37 assumption).

CMS events:
- `cms.PagePublished`, for the sitemap (CMS-06) and webhooks.
- CMS consumes `commerce` and `learning` "slug changed" events in R3+, to create redirects (CMS-07).

## 6. Learning (`learning_*`, entitlement `learning`)

All Learning tables are **T**.

| Entity (table) | Key fields | Relationships, cross-module refs | Catalogue |
|---|---|---|---|
| Course (`learning_courses`) | `title`, `slug`, `status` (`draft`, `published`, `archived`), `level`, `estimated_minutes`, `cover_file_id`, `instructor_name`, `instructor_bio` (MVP text; R2: `instructor_user_id`), `access_kind` (`lifetime`; R2: `days`), `access_days` | unique (`slug`). A course needs no product (LRN-01) | LRN-01 |
| Section (`learning_sections`) | `course_id`, `title`, `position` | Shown as "module" in the UI. The table is named `section` so that it is never confused with a platform module *(A-5)* | LRN-01 |
| Lesson (`learning_lessons`) | `section_id`, `type` (`text`, `file`, `video`, `live`, `quiz`), `title`, `body`, `position`, `is_required`, `is_preview` (R2), `quiz_ref` (→ Assessment quiz ID, for `quiz` lessons), `requires_pass` (ASM-07), `video_asset_id` | `quiz_ref` is checked through `assessment/contract` | LRN-02, LRN-03, ASM-07 |
| Lesson attachment (`learning_lesson_files`) | `lesson_id`, `file_id` (FK `core_files`, private) | | LRN-02 |
| Video asset (`learning_video_assets`) | `provider`, `provider_asset_id`, `status`, `duration_s` | Provider chosen in the Learning architecture (Q21, ADR-0006) | LRN-03 |
| Learner (`learning_learners`) | `contact_id` (FK `core_contacts`), `first_enrolled_at` | Role data only. unique (`contact_id`) | LRN-05, LRN-07a |
| Enrollment (`learning_enrollments`) | `contact_id`, `course_id`, `status` (`active`, `completed`, `revoked`, `expired`), `starts_at`, `expires_at` (null = lifetime, D6), `completed_at`, `progress_bp` | **unique (`contact_id`, `course_id`)**: one enrollment per learner and course. States: `state-machines.md` §6 | LRN-05, LRN-06, LRN-07a |
| Enrollment source (`learning_enrollment_sources`) | `enrollment_id`, `source_type` (`order_line`, `manual`, `bulk`, `seat`), `source_ref`, `granted_by`, `revoked_at`, `revoke_reason` | **unique (`source_type`, `source_ref`)**: the idempotency key for grants. A learner who bought a course and was also enrolled by staff has two sources and one enrollment. Revoking one source keeps the enrollment while another source is active | LRN-05, LRN-07a, LRN-07b |
| Lesson progress (`learning_lesson_progress`) | `enrollment_id`, `lesson_id`, `completed_at`, `last_position_s` (video resume) | unique (`enrollment_id`, `lesson_id`) | LRN-06 |
| Certificate (`learning_certificates`) | `enrollment_id`, `code` (random, public), `issued_at`, `file_id` | unique (`code`). Verified on the tenant's domain | LRN-13 (R2) |

The `learning/contract` offers:
- `GrantEnrollment(ctx, contactID, courseID, source)`, which is idempotent per source;
- `RevokeSource(ctx, source, reason)`;
- `HasAccess(ctx, contactID, courseID)`;
- `CourseSummary(ctx, courseID)`, which returns a DTO.

Learning events:
- `learning.EnrollmentCreated{EnrollmentID, ContactID, CourseID, Source}`, published once per *source*, so that Commerce can mark a specific line fulfilled;
- `learning.EnrollmentRevoked{EnrollmentID, Source, Reason}`;
- `learning.LessonCompleted`;
- `learning.CourseCompleted{EnrollmentID, ContactID, CourseID}`;
- `learning.CertificateIssued` (R2).

Learning consumes:
- `commerce.OrderPaid`: for each `course` line, `GrantEnrollment(source = order_line:<id>)`;
- `commerce.OrderLineRefunded` and `commerce.OrderCancelled` (for paid lines): `RevokeSource(order_line:<id>)` (Q11: a refund revokes access);
- `assessment.AttemptGraded`: when the attempt's context is a lesson of this course and the attempt passed, it marks the lesson complete and recomputes completion;
- `core.ContactsMerged`.

## 7. Assessment (`assessment_*`, entitlement `assessment`)

All Assessment tables are **T**.

| Entity (table) | Key fields | Relationships, cross-module refs | Catalogue |
|---|---|---|---|
| Question (`assessment_questions`) | `type` (`single`, `multiple`, `true_false`; R2: `fill_in`, `essay`), `body`, `options jsonb` (each option has an ID, text and an `is_correct` flag), `explanation`, `difficulty`, `category_id`, `version` | **Correctness never leaves the server before submission** (ASM-08): the DTO sent to the player has no `is_correct` | ASM-01 |
| Question category and tag (`assessment_categories`, `assessment_tags`, `assessment_question_tags`) | `name`, `parent_id` | | ASM-01 |
| Quiz (`assessment_quizzes`) | `title`, `time_limit_s` (nullable), `attempt_limit` (nullable = unlimited), `pass_mark_bp`, `shuffle_questions`, `shuffle_options`, `show_results` (`never`, `after_submit`, `after_close`), `show_answers`, `status` | | ASM-06 |
| Quiz question (`assessment_quiz_questions`) | `quiz_id`, `question_id`, `position`, `points` | unique (`quiz_id`, `question_id`) | ASM-06 |
| Attempt grant (`assessment_attempt_grants`) | `contact_id`, `quiz_id`, `attempts_allowed`, `attempts_used`, `valid_until`, `source_type` (`order_line`, `manual`), `source_ref` | unique (`source_type`, `source_ref`). Used for standalone paid tests, not for course quizzes | ASM-13 (R2) |
| Attempt (`assessment_attempts`) | `quiz_id`, `contact_id`, `context_type` (`lesson`, `grant`), `context_ref` (→ Learning lesson ID, or a grant FK), `status`, `started_at`, `deadline_at`, `submitted_at`, `score`, `max_score`, `score_bp`, `passed`, `graded_at`, `graded_by` | **unique (`quiz_id`, `contact_id`, `context_type`, `context_ref`) where `status = 'started'`**: one active attempt (ASM-08). States: `state-machines.md` §7 | ASM-08 |
| Attempt question (`assessment_attempt_questions`) | `attempt_id`, `question_id`, `question_version`, `position`, `option_order jsonb`, `points` | A snapshot of what this attempt showed, so that later edits to the bank do not change a past attempt | ASM-08 |
| Attempt answer (`assessment_attempt_answers`) | `attempt_id`, `attempt_question_id`, `response jsonb`, `saved_at`, `is_correct`, `points_awarded`, `feedback` (R2) | unique (`attempt_question_id`). Autosave is an upsert (`queries.md#upserts`) | ASM-08, ASM-10 |

The `assessment/contract` offers:
- `StartAttempt(ctx, quizID, contactID, context)`. The caller has already checked access: Learning checks the enrollment, and a grant is checked inside Assessment;
- `QuizSummary(ctx, quizID)`;
- `BestResult(ctx, quizID, contactID, context)`;
- `GrantAttempts(ctx, ...)` (R2).

Assessment events:
- `assessment.AttemptSubmitted{AttemptID}`;
- `assessment.AttemptGraded{AttemptID, QuizID, ContactID, ContextType, ContextRef, ScoreBp, Passed}`. It replaces the `AttemptPassed` example in ADR-0005: one event carries pass or fail;
- `assessment.AttemptsGranted{GrantID, Source}` (R2).

Assessment consumes:
- `commerce.OrderPaid`: for `test` lines, it creates an attempt grant (R2, ASM-13);
- `commerce.OrderLineRefunded`: it voids the unused attempts of that grant;
- `core.ContactsMerged`.

## 8. Future modules (sketch)

Only how they attach to Core and to the first modules. Their own entities are designed when they enter R3.

| Module | Role data keyed by `contact_id` | Attaches to Commerce, Learning, Assessment | Events published / consumed |
|---|---|---|---|
| **Ticketing** (`ticketing_*`, R3) | `ticketing_requesters(contact_id)`; tickets have `requester_contact_id` | `ticketing_ticket_links(ticket_id, target_type, target_id)`, where the targets are an order, an enrollment or an attempt by ID, resolved for display through `commerce/contract`, `learning/contract` and `assessment/contract` (TKT-05) | Publishes `ticketing.TicketSolved` (timeline). Consumes `core.ContactsMerged`. With CUS-08, the contact form becomes a ticket channel |
| **CRM** (`crm_*`, R3) | `crm_leads(contact_id)`, deals with `contact_id` and an organisation (a Core Contact of kind `organisation`) | Reads summaries for the 360° view through contracts. A won deal creates an order (`commerce/contract`, ORD-05) or seats (`learning/contract`, LRN-15) in the Later wave | Consumes `commerce.OrderPaid`, `learning.CourseCompleted` and `assessment.AttemptGraded` for segments (CRM-05). Publishes `crm.DealWon` |
| **TMS** (`tms_*`, Later) | Shippers and consignees are Contacts | Acts as a carrier for Commerce shipping (TMS-09). Commerce publishes `commerce.ShipmentRequested`. TMS creates a consignment and publishes `tms.ConsignmentDelivered`, which a Commerce listener applies to the shipment. No contract edge in either direction | Tracking ingestion on its own role (ADR-0006 §2) |

In the house tenant (ADR-0007), Ticketing and CRM run like in any tenant. Customer tenants appear as organisations with `external_refs.platform_tenant_id`.

## 9. Cross-module event catalogue (MVP and R2)

Every consumer is a **queued listener** on its own module's queue, unless stated otherwise (ADR-0005 §5, ADR-0006 §1). It carries `TenantID`, uses the `tenancy.Job` middleware, and skips the work when its module is not entitled (`ShouldQueue`, `events.md#job-methods`).

| Event | Publisher | Consumer | Effect | Idempotency key |
|---|---|---|---|---|
| `core.TenantProvisioned` | Core | each entitled module | Seed defaults, then set `ready_at` | (`tenant_id`, `module`) |
| `core.TenantPlanChanged` | Core | each module | Seed newly entitled modules. Data of removed modules is kept but hidden | (`tenant_id`, `module`) |
| `commerce.OrderPaid` | Commerce | Learning | Grant an enrollment per `course` line | (`order_line`, line ID) in `learning_enrollment_sources` |
| `commerce.OrderPaid` | Commerce | Assessment (R2) | Grant attempts per `test` line | (`order_line`, line ID) in `assessment_attempt_grants` |
| `commerce.OrderPaid` | Commerce | Core notifications | Order confirmation and access email (ADM-04) | `dedupe_key = order_paid:<order_id>` |
| `commerce.OrderPaid` | Commerce | Core usage | Add to the `gmv_minor` and `orders` meters | (`order`, ID) in a usage dedupe set *(A-6)* |
| `learning.EnrollmentCreated` | Learning | Commerce | Mark the line `fulfilled` when `Source = order_line:<id>` | Status guard `awaiting_fulfilment → fulfilled` |
| `learning.EnrollmentCreated` | Learning | Core notifications | Access email for manual enrollment (LRN-07a). For paid enrollments, ADM-04 already covers access | `dedupe_key = enrolled:<source>` |
| `commerce.OrderLineRefunded` | Commerce | Learning, Assessment (R2) | Revoke the source, void the unused attempts | Source revocation is a guarded update |
| `assessment.AttemptGraded` | Assessment | Learning | Mark the quiz lesson complete if it passed. Recompute progress and completion | unique (`enrollment_id`, `lesson_id`) |
| `learning.CourseCompleted` | Learning | Learning (R2) | Issue the certificate | unique (`enrollment_id`) on certificates |
| any public event | each module | Core timeline (R2), Core webhooks (R3) | Timeline entry, webhook delivery | `dedupe_key = <event>:<id>` |

**Delivery guarantee and its gap.** Events dispatched in a transaction wait for the commit, and queued listeners are pushed only after the commit (`events.md#database-transactions`, `queues.md#jobs-and-database-transactions`). If the process dies between the commit and the push, or if a listener fails after the commit, the order stays saved and the event is lost: the framework reports the listener error and moves on. For the money-critical flows (`OrderPaid` → enrollment, attempt grant, confirmation email), each consumer is idempotent, and a **reconciliation sweep** per tenant re-dispatches `OrderPaid` for paid orders that still have unfulfilled course or test lines after 10 minutes. An outbox table is the next step if the sweep proves too slow. It is already the first step of extraction (ADR-0005 §9). *(A-7)*

## 10. Assumptions and open points

| # | Assumption or open point | Owner, resolution |
|---|---|---|
| A-1 | A minimal platform audit (`core_platform_audit`) ships with COR-03 in the MVP. The tenant audit log (ADM-03) is R2, but operator actions on a tenant are recorded from the MVP in the platform audit | Tech lead, COR-03 design |
| A-2 | **Resolved by ADR-0008.** The `users` RLS exception is gone: operators and staff are in the central `users` table, and end users are in each tenant database's `users` table. End users are protected like any tenant data (their own database and database role), plus host-only cookies, the surface-aware provider and the session `realm` check (§3.2). Remaining risk: the tenant database must be bound before `auth.Session` loads the user on storefront hosts (ADR-0008 B1) | Tech lead, COR-01 (F-001) and CUS-01 design |
| A-3 | Invitations are tenant-scoped, and their accept URL includes the tenant | COR-05, LRN-07a design |
| A-4 | A tenant with Commerce but without `commerce.warehouse` cannot sell physical products. A product type that needs stock needs Warehouse, and one that needs shipping needs Shipping | Product manager, PLT-15 and Q37 |
| A-5 | Course "modules" are stored as `learning_sections` to avoid a clash with platform modules. UI copy still says "module" | Business analyst, LRN-01 |
| A-6 | Usage meters (`core_tenant_usage`) are approximate for GMV until the R2 metering feature defines exact recount jobs. Quotas that block actions (COR-09) recount from the module's own data inside `tenancy.Run` (in the tenant database), and do not trust the meter alone | COR-09 design |
| A-7 | The reconciliation sweep is enough for the MVP volumes (Q20: under 100 orders a day per tenant) | Revisit at R2 load tests |
| A-8 | Q33 is **open**. If the product owner rejects D17 (for example a single customer login across tenants), §3.2 changes. Everything else in this document is independent of Q33 | Product owner |
| A-9 | Addresses are a free-text snapshot on the order in the MVP (Q14). The structured address book (CUS-02) is Core data on the Contact in R2 | Business analyst, SF-05 |
