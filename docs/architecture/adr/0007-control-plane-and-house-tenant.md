# ADR-0007: Control plane on a central domain, and the house tenant

- Status: accepted
- Date: 2026-12-03
- Deciders: product owner, tech lead
- Approval: accepted by the product owner on 2026-12-03, directly in the planning conversation.
- Related: ADR-0004 (tenancy), ADR-0005 (modules), ADR-0006 (deployment). Catalogue: COR-03, COR-04, COR-05, COR-08, COR-09, COR-10, COR-11, COR-12, COR-13, COR-15, COR-16, COR-20, COR-25, COR-26, SIGN-01 to SIGN-12 (which replace COR-24), ADM-03, ADM-09. Questions: Q13, Q28, Q29, Q30, Q33, Q35, Q36, Q39, Q40. Decisions: D14, D17, D20.
- Companion documents: `docs/architecture/domain-model.md`, `docs/architecture/roles-and-permissions.md`, `docs/architecture/state-machines.md`
- Amended by ADR-0008 (2026-12-03, central database and one database per tenant):
  - The control plane uses **only the central database**. It never opens a tenant database for its own screens.
  - `ProvisionTenant` now also creates the tenant's database and role, migrates and seeds it, through the durable workflow `ProvisionTenantDatabase` (§5.1, ADR-0008 §6.1).
  - Isolation from operators rests on separate databases and per-tenant database roles instead of RLS. Impersonation reads the impersonated tenant's own database inside `tenancy.Run`; metrics read only the central `core_tenant_usage`.
  - Operators and staff are central `users`; end users are `users` rows in their tenant's database.
  - Mentions of RLS, `app_runtime`, `NOBYPASSRLS` and silo tenants below are read in that light; the affected passages say so inline.
- **Amended by [ADR-0009](0009-per-tenant-workers-queues-and-storage.md) (accepted 2026-12-03; first recorded here as a proposed amendment the same day).** The control plane gains a per-tenant "Infrastructure" view and actions, still on the central database only:
  - it reads `core_plan_infra`, `core_tenant_infra`, `core_queue_lanes`, `core_tenant_lanes`, `core_tenant_queue_states`, `core_failed_jobs`, `core_tenant_queue_metrics`, `core_storage_locations` and `core_tenant_storage` (ADR-0009 §1.1);
  - operators edit plan infrastructure defaults and per-tenant overrides, pause and resume a tenant's queues, retry, forget and flush a tenant's failed jobs and workflow runs, and move a tenant to a lane or storage location (ADR-0009 §4.2);
  - screens show counts, states, timings and reason codes, never job payloads, error texts or file contents (D21);
  - every action is audited in `core_platform_audit`; permissions in `roles-and-permissions.md` §3;
  - control-plane jobs stay on `core-high`/`core`, which carry no tenant-triggered work and no tenant limit, so a tenant can never slow a suspension or a provisioning step (ADR-0009 §2.1).

## Context

The product owner asked two questions:
1. Should the platform operator (the super admin) have its own central domain, managed separately from the tenants?
2. Should the operator **use the platform's own modules** (orders, payments, tickets, courses…) to run its own SaaS business?

What is already decided and constrains the answer:
- ADR-0004 §3 already reserves `admin.<platform-domain>` for the "platform admin" surface: no tenant, platform tables only. ADR-0006 routes `admin.` to the `web-backoffice` role.
- ADR-0004 §2 (superseded by ADR-0008): the runtime database role `app_runtime` is `NOBYPASSRLS`. Every tenant-owned table has a fail-closed RLS policy. Only the migrator role bypasses RLS, and only the deploy step holds its URL. *Since ADR-0008: tenant data is in per-tenant databases; the runtime's central role cannot connect to them, and each tenant's role connects only to its own database.*
- ADR-0005: Platform Core lives in the root packages and must never import `app/modules/...`. Modules reach Core, never the other way round. The boundary test enforces it.
- The framework allows **one `auth.Session` middleware for one user type**. Roles such as administrators are stored on the user and checked in abilities (`authentication.md#the-session-middleware`). The identity proposal D17 (open as Q33) puts operators and tenant staff in one identity store, with memberships for staff only.
- D14: tenant billing is manual and offline at the MVP. D20: each tenant collects money through its own merchant account. The platform's merchant account is used only to bill tenants.
- Q13: each tenant is the data controller of its customers' personal data, and our company is the **processor**.
- Commerce has no subscription, proration or dunning model. Subscriptions for tenants' customers (PLT-19) are a "Could" item for R3+.

Forces:
- The control plane must keep working when a business module is disabled, broken or being deployed. Provisioning and suspension are the levers the operator needs most during an incident.
- The operator is a high-value target. A stolen operator session must not be a key to every tenant's data.
- Dogfooding is cheap quality assurance, but it must not create special code paths in the modules.
- The team is small. A second application or service doubles pipelines, auth and observability.

## Decision

### 1. The control plane is a Platform Core surface on `admin.<platform-domain>`

| Surface | Host | Who | Data it may touch |
|---|---|---|---|
| **Control plane** (operator console) | `admin.<platform-domain>` | Platform operators only | The **central database** only (`core_tenants`, `core_tenant_databases`, `core_db_clusters`, `core_tenant_domains`, `core_plans`, `core_tenant_modules`, `core_tenant_usage`, `core_platform_audit`, `core_impersonation_grants`, and the billing tables from R2) |
| Tenant back office | `app.<platform-domain>/t/{tenant}/...` | Tenant staff, by membership | The tenant's own database, inside `tenancy.Run` |
| Tenant storefront and learner area | `{tenant}.<platform-domain>` or a custom domain | Guests, customers, learners | The tenant's own database, inside `tenancy.Run` |
| Public API | `api.<platform-domain>` | API credentials of one tenant | The tenant's own data |

The control plane holds:
- the tenant registry and the tenant lifecycle (COR-05, COR-08), including each tenant's database status, schema version and cluster (ADR-0008);
- plans, entitlements and sub-entitlements (COR-04);
- provisioning (COR-05) and domains (COR-07);
- platform health: queue depth from `queue.From(ctx).Sizes(...)` (`queues.md#counting-jobs`), failed workflow runs (`workflow:list --status failed`, `workflows.md#commands`), and per-tenant usage;
- the platform audit log;
- impersonation grants (COR-13), from R2;
- operator accounts and platform roles (COR-12), from R2;
- the tenant billing records (COR-10, COR-11), from R2.

**It is built in Platform Core, never on top of a business module.**
- Its handlers live in Core packages (`handlers/<resource>/`, for example `handlers/tenants`, `handlers/tenantplans`, `handlers/tenantsuspensions`), and its routes are a domain group in `routes/web.go`: `route.Domain(<admin host>).Group(...)` (`routing.md#domain-routing`). Routes with a domain take precedence over routes without one, so the admin host never falls through to tenant routes.
- The ADR-0005 boundary test already fails when a Core package imports a module. The control plane therefore cannot depend on Commerce by construction.
- **Provisioning writes central Core tables** in one transaction, then **creates the tenant database** through the Core workflow `ProvisionTenantDatabase` (create the role and the database, run the tenant migrations, seed Core defaults, mark ready; ADR-0008 §6.1), and then dispatches the Core event `TenantProvisioned{TenantID, Modules}`. Each entitled module seeds its own defaults in the tenant database in a queued listener that is idempotent (keyed by the tenant) and reports back through a Core contract (`core_tenant_modules.ready_at`). A failing module listener leaves that module "not ready" for that tenant. It does not roll back or block the tenant, and the other modules are unaffected.
- **Suspension, reactivation and plan changes only write central Core tables.** Modules learn about them through `RequireModule` and the tenant status check in `tenancy.Scope`, which read central Core tables (cached per tenant). No module code has to run for a suspension to take effect.
- Control-plane jobs run on the `core` queue only (ADR-0006), so a backlog on `commerce` or `assessment` never delays a suspension or a provisioning step.
- Process role: in Phase 1, `admin.` is served by `web-backoffice`, as ADR-0006 says. In Phase 2, it gets its **own deployment of the same role** (`web-control`, one or two replicas, its own hostname at the ingress), so tenant back-office load cannot starve the control plane, and the ingress can apply the IP allow-list at the edge too. This is a deployment change only.

**Operator identity and sessions (within the single `auth.Session` user type).**
- Operators are rows of the one `users` table with `kind = 'operator'` and a `platform_role`. They have no tenant memberships. A person who also works inside the house tenant (§2) has a separate staff identity there. This is the same "two logins" rule that Q33(c) proposes for staff who are also customers.
- `FindForLogin` is surface-aware: on the admin host it finds only `kind = 'operator'` rows, and on `app.` it finds only `kind = 'staff'` rows (a custom `Users` provider, `authentication.md#finding-users-yourself`). A route middleware on the admin group checks `kind = 'operator'` again after `auth.Session` has loaded the user, because route middleware always run after `auth.Session` (`middleware.md#ordering`). This makes the surface check independent of how the provider learns the host (verification item C5).
- Session cookies are host-only (`SESSION_DOMAIN` empty, ADR-0004 §3), so an operator session cookie is never sent to `app.`, `api.` or a tenant host, and the reverse holds too.
- **Stricter controls** on the admin route group. They are application middleware, because the framework settings are global (`SESSION_LIFETIME` applies to every session, `session.md#configuration`):

| Control | Mechanism | Grounding |
|---|---|---|
| MFA, required for every operator, at every sign-in | TOTP, with the secret and recovery codes stored as `crypt.Encrypted` fields. WebAuthn later. | `encryption.md` documents encrypted fields and shows two-factor recovery codes. The framework has no TOTP: a library is needed (C1). |
| Short sessions | An `OperatorSession` route middleware stores `authenticated_at` and `last_seen_at` in the session. Idle timeout 30 minutes, absolute lifetime 12 hours (proposals). It invalidates the session when either passes. | `session.md` (session data, `Invalidate`) |
| No "remember me" | Operator sign-in always passes `false` as the remember argument. The `remember_web` cookie would otherwise last 400 days. | `authentication.md#remembering-users` |
| Optional IP allow-list | A middleware with settings reads `OPERATOR_ALLOWED_CIDRS` (read once in `configure`) and answers `404` when `r.IP()` is outside the list. Needs the ingress in `m.Proxies`. | `requests.md`, `middleware.md#middleware-with-settings`, `middleware.md#trusting-proxies` |
| Re-authentication for dangerous actions | Purge, moving a tenant database to another cluster, a write-scope impersonation grant and changing operator roles ask for the password and a fresh TOTP code (valid for 5 minutes). | Application code |
| Login throttling | Rate limit on failed attempts, keyed by email and IP | `authentication.md#throttling-login-attempts` |
| Audit | Every non-GET operator request writes `core_platform_audit` (operator, action, target tenant, IP, user agent) | Application code |

**Operator MFA is part of the MVP** (COR-03, D21). The MVP console can create and reconfigure every tenant, so it is the most valuable account on the platform from day one. The installed framework docs (v0.1.1) offer no MFA or TOTP feature. They only document encrypted model fields, which can hold the secret and recovery codes. MFA is therefore verification item C1, with a fallback.

### 2. The house tenant ("tenant zero")

The operator's own business runs as an **ordinary tenant**, flagged `core_tenants.is_house = true`:

| Need of the operator | Module in the house tenant | Available |
|---|---|---|
| Marketing site (`www.<platform-domain>`) | CMS, with `www.` as the house tenant's custom domain | From the MVP modules (CMS-01) |
| Onboarding academy for tenant admins | Learning (and Assessment for certification quizzes) | From the MVP modules |
| Tenant support | Ticketing | R3 (TKT-01…06). Until then, email. |
| Leads and sales | CRM | R3 (CRM-01…04) |
| Selling SaaS subscriptions | Commerce, only after the switch criteria in §3 hold | Later |

Rules:
- **No special code paths in modules.** No module reads `is_house`. The boundary test (ADR-0005 §8) fails when `is_house` or `IsHouse` appears under `modules/`. The flag is read only by Core control-plane code, for these purposes:
  - the lifecycle automation never moves the house tenant to `past_due`, `suspended`, `cancelled` or `purged` (an operator may still suspend it by hand);
  - it is excluded from tenant billing and from revenue metrics (GMV of the operator's own sales is not platform GMV);
  - it gets an internal plan with every module.
- **It is not literally ID 0.** The name "tenant zero" is only a nickname. A Go `int64` zero value means "no tenant set", so a bug that forgets to set `TenantID` must never land in a real tenant. The house tenant gets an ordinary ID, created by a seeder or a `tenants:create-house` command. A partial unique index (`unique (is_house) where is_house`) allows at most one house tenant.
- **Isolation is the same as for everyone else.** The house tenant's data is in its own tenant database (ADR-0008 §10). Operators reach it as *staff members of the house tenant* on `app.<domain>/t/<house>`, with their staff identity, never through the control plane.
- **Tenant admins as house customers.** In the house tenant, a customer tenant's admin is a Contact (and, with CRM, an organisation linked to the customer tenant). A tenant admin who opens a support ticket or takes an onboarding course uses an end-user account of the house tenant. That is a second login (D17, Q33(a)). Single sign-on from a tenant back office into the house portal is a later option (open decision).
- **Linking house records to customer tenants** (for example a ticket that is about tenant `acme`) uses an external reference on the house tenant's Contact or organisation (`platform_tenant_id`). It is filled through the house tenant's ordinary integration surfaces: import at first, then the public API and webhooks (COR-21, COR-22). Core never writes into module tables of the house tenant, because Core cannot import modules (ADR-0005).
- **Data roles.** For the house tenant's data, our company is the **controller**, not a processor. The house tenant's privacy notice is our own.

### 3. Tenant billing sits behind a Core billing contract, not on Commerce orders

**MVP (D14).** Billing is manual. The operator assigns a plan in the console, invoices outside the system, and moves the tenant through the lifecycle by hand. Core stores `core_tenants.billing_mode = 'manual'`.
- The console still goes through the **billing contract** (a Core `billing` package of plain functions, see §5.4). Its only MVP implementation is manual: it records what the operator did and emits the same normalised billing events that a provider will emit later.
- A Go interface with several implementations is added only when the second implementation arrives (principle 3 in `overview.md`). The function signatures are the contract from day one, so callers do not change.

**R2 (COR-10, COR-11).** The billing contract gets its first automated implementation:
- Core owns the platform-level records: `core_subscriptions` (tenant, plan, period, status, provider reference) and `core_billing_events` (normalised inbound events with a unique provider event ID, for idempotency).
- **The tenant lifecycle reacts only to normalised billing events**: `SubscriptionActivated`, `InvoicePaid`, `PaymentFailed` and `SubscriptionCancelled`. It does not care which provider produced them. See `state-machines.md` §1.
- **Commands** go the other way: start a subscription, change the plan (with the proration rule from Q29) and cancel.
- **The first automated provider is an external billing provider**, chosen in a separate ADR with the finance answer to Q30 (a Vietnamese gateway with recurring charges, or bank transfer against e-invoices plus automated reconciliation). Its webhooks arrive on a Core `Bare` route on `api.` and are recorded in `core_billing_events`.
- **Absence of a signal never suspends a tenant.** If the billing provider (or later the house tenant's Commerce) is down, tenants stay in their current state. Only an explicit `PaymentFailed` followed by the end of the grace period does. The operator can always override the state by hand. This is what keeps suspension working when billing or Commerce is broken.

**Why not Commerce orders now.**
- Commerce has no subscription, proration, renewal or dunning model. Building them for platform billing would pull PLT-19 forward and couple the platform's revenue to Commerce's roadmap and incidents.
- A Commerce outage would become a billing outage, and the operator's reaction to a Commerce incident (suspending a tenant) would depend on the module that is failing.
- The integration would cross a boundary that ADR-0005 forbids: Core cannot listen to Commerce events. The house tenant's Commerce could only reach Core through the public webhooks (COR-22), like any external system. That is acceptable later, and it is real dogfooding, but it needs COR-22 first.

**Criteria to switch the provider to the house tenant's Commerce.** All of them must hold:
1. Commerce supports recurring products (PLT-19) with renewal, a stated proration rule, failed-payment retries and dunning, and has done so in production for paying tenants' customers for at least three months.
2. Commerce issues VAT e-invoices for business buyers (PAY-11, PAY-12), and the house tenant can use the platform's own merchant account (D20) and e-invoice provider.
3. Outbound webhooks (COR-22) are signed, retried and logged, and the billing endpoint in Core consumes them idempotently.
4. Refunds and reconciliation (PAY-06, PAY-08) exist, so that finance can close the books from Commerce data.
5. The fallback holds: Core keeps working, and tenants are not suspended, when Commerce or its webhooks are down (the "absence of a signal" rule above).
6. The switch is cheaper than the external provider over 12 months, including the work in 1–4.

### 4. The operator does not operate tenants' orders and payments

Cross-tenant access by the operator is limited to **two paths**.

**(a) Aggregated, read-only platform metrics.**
- GMV, orders per day, active learners, storage, staff seats and usage against quotas are written into the platform-level table `core_tenant_usage` (tenant, meter, period, value). Money is stored in minor units.
- Modules write their own meters through a Core metering function, called from their own listeners or from a per-tenant job that runs inside `tenancy.Run` (a scheduled `OnOneRunner` task fans out one job per tenant, `scheduling.md#running-on-one-runner`). The metering function writes to the central database on the `central` connection, for the tenant in the context only (ADR-0008 §3.4). Core never reads module tables, and no process queries several tenant databases (ADR-0008 §8).
- The table holds aggregates only: no names, emails, addresses, order lines or payment details.
- The control plane, the operator dashboard (COR-20) and quotas (COR-09) read only this table.

**(b) Support access through audited impersonation (R2, COR-13).**
- **Who:** a platform role that has the `impersonate` permission (support or owner, see `roles-and-permissions.md`).
- **What:** one named back-office staff user of one tenant. End users (customers and learners) are never impersonated: their data is reached, if at all, through the tenant's staff screens during a staff impersonation.
- **Reason and time limit:** a reason is required (free text plus a ticket reference). The default duration is 60 minutes and the maximum is 4 hours (proposals).
- **Scope:** **read-only by default**. Every non-GET request is refused during a read-only impersonation. A write scope needs a stronger reason and, when the tenant requires approval, the tenant's approval for write access.
- **Consent (Q35):** a tenant setting `impersonation_policy` with the values `reason_only` (the default for standard plans) or `approval_required` (the default for enterprise tenants and tenants on a dedicated cluster). With `approval_required`, a tenant owner or admin approves or rejects the request in the back office. The request expires when nobody answers within 24 hours.
- **Actions never allowed while impersonating**, even with a write scope:
  - changing passwords, MFA or email;
  - creating API keys;
  - viewing or changing payment-provider credentials;
  - changing memberships or the tenant owner;
  - exporting data;
  - deleting the tenant.
- **Visibility:** a banner in the back office for the whole session. The tenant's own audit log (ADM-03) records the start, the end and every write, under "operator X as user Y". The platform audit records the same.
- **Mechanism** (all documented primitives, see verification items C2 and C3):
  1. The console creates a `core_impersonation_grants` row (operator, tenant, target user, reason, scope, `expires_at`, `consumed_at`, `ended_at`).
  2. It redirects to a single-use temporary signed URL on `app.` (`urls.TemporarySignedRoute` valid for 60 seconds, checked by `middleware.ValidateSignature`, `urls.md#signed-urls`). Session cookies are host-only, so the hand-off has to be a URL.
  3. The handler consumes the grant atomically (`update ... where consumed_at is null`), logs in the target with `auth.Login(r, &user, false)` (`authentication.md#logging-in-a-user-you-already-have`), and stores the grant ID in the session.
  4. An `Impersonation` middleware on the back-office group checks the grant on each request (expiry, `ended_at`, scope), shares the banner prop, and audits writes.
  5. Ending the session uses `r.Session().Invalidate()` (`session.md`), **not `auth.Logout`**. `auth.Logout` also logs out the target user's "remember me" cookies on every device (`authentication.md#logging-out`), which would sign the real user out.
- **The tenant's data is read inside `tenancy.Run` for that tenant, in that tenant's own database and with that tenant's database role**, exactly as for the real user. Impersonation adds no bypass. The grant itself, and the target staff user, are central. The tenant audit entries are written in the tenant database with the grant ID as a plain reference.

**Why only these two paths:**
- **Processor role (Q13).** For tenant data we act only on the tenant's documented instructions. A console that browses or edits any tenant's orders, payments or learners turns every operator into a standing data user. That is hard to justify in the processing agreement and under Vietnam's personal data rules.
- **Bypass risk.** A super-admin path that reads tenant tables needs runtime credentials that reach every tenant database (formerly a `BYPASSRLS` role, ADR-0004). Either way, one bug or one stolen operator session exposes every tenant at once. The fail-closed guarantee of ADR-0008, and the guard and `AssertIsolated` tests, would then no longer describe the real system.
- **Least privilege.** Metrics need aggregates, not rows. Support needs one tenant's screens for one hour, with the tenant's knowledge, not standing access to everyone.
- **Trust as a product feature.** Vision principle 3 already promises "audited, time-limited impersonation". This ADR makes it the only way in.

**System operations are not "operator access".** Provisioning, export (COR-15), purge (COR-16) and the per-tenant metering jobs run as system jobs for one tenant at a time: inside `tenancy.Run`, or, for creating, migrating and dropping the database itself, with the provisioning and migrator roles (ADR-0008 §3.2, §6). They do not show tenant rows to operators. An export started by the operator at offboarding is delivered to the tenant owner, not to the operator (a change to COR-15, see "Open decisions").

### 5. Self-service signup (deferred), extension points required now

The product owner wants public self-service signup and payment for clients, delivered **last**: wave SS, items SIGN-01 to SIGN-12 (D22). Nothing of the signup flow is built before then. The extension points below are fixed now, so that SS adds a surface and a billing provider, not a redesign.

#### 5.1 Provisioning: one entry point, `ProvisionTenant`

- Core has **one** provisioning action, `actions.ProvisionTenant(ctx, ProvisionRequest) (Tenant, error)`, in `actions/tenants.go`. It is the **only code that moves a tenant into `provisioning`**.
  - Today the operator console calls it, and so do tenant templates (PLT-12) and the house-tenant seeder (COR-25).
  - In SS, the signup flow calls it (SIGN-07).
- **No provisioning logic in console handlers.** The `handlers/tenants` `Store` handler validates the form, authorises the operator, and calls the action. Nothing else.
- **Where it starts.** A self-service signup enters the registry **before** provisioning (SIGN-02). A Core action, `actions.RegisterSignup`, creates a `core_tenants` row in `pending_verification`. That row holds the slug for a limited time, and has no entitlements, no active domain, no memberships and no module data. Then the gates run in this order:
  1. `pending_verification`: the email is verified (SIGN-03).
  2. `pending_approval`: only when the operator's manual-approval switch is on (SIGN-12). Approval comes **before** payment, so that nobody is charged and then rejected.
  3. `pending_payment`: only for a paid plan without a trial, or a trial that requires a card (Q39). The tenant waits for the billing contract's `InvoicePaid` or `SubscriptionActivated` (SIGN-06).
  4. `ProvisionTenant`: `pending_*` → `provisioning` → `trial` or `active`.

  The console path skips the gates: `ProvisionTenant` creates the row and provisions it in one call. Either way, the provisioning transaction is the same code.
- **Idempotency.**
  - `ProvisionRequest` carries an `IdempotencyKey`, stored in `core_tenants.provisioning_key` with a unique constraint.
  - Console: a key generated when the form is rendered, so a double submit returns the same tenant.
  - Signup: `signup:<tenant_id>` of the pending row. A retried payment webhook is first de-duplicated by `core_billing_events (provider, provider_event_id)`. Even if it is processed twice, `ProvisionTenant` finds the key and the status already past `pending_*`, and returns the existing tenant. It never creates a second tenant.
  - Signing up again with an email that is still pending resends the verification instead of creating a row (SIGN-02).
- **What the transaction writes:** in one central transaction, the tenant (or its pending row), the primary domain, entitlements copied from the plan, the owner membership or invitation, and the `core_tenant_databases` row (`creating`). It starts the `ProvisionTenantDatabase` workflow with `workflow.StartOnce` keyed by the tenant, inside the same transaction (`workflows.md#starting-a-run-once`). Settings defaults are seeded in the tenant database by the workflow. The workflow dispatches `core.TenantProvisioned` when the database is ready. Module seeding stays asynchronous and idempotent (§1).
- `ProvisionTenant` stays an **action** and the single entry point. The infrastructure part (role, database, migrations, seeding) is a **durable workflow**, because it has several external side effects that must each happen once, with retries and a cleanup on failure (ADR-0008 §6.1, `state-machines.md` §0.1).
- **The SS wrapper.** The process that waits for verification, approval and payment is a workflow, `SignUpTenant`:
  - started with `workflow.StartOnce` keyed by the pending tenant's ID;
  - waits for each gate's token with `run.WaitWithin`;
  - ends by calling `ProvisionTenant`, or by deleting the pending row when a gate times out or approval is rejected (`workflows.md#starting-a-run-once`, `workflows.md#waiting-and-resuming`).

  It is not built now.
- Pending rows never had tenant data. Expired or rejected signups are therefore deleted (the slug is released), and a record is kept in `core_signups` and the platform audit.

#### 5.2 Tenant lifecycle states

The `core_tenants.status` enum gets **every** state now, even the ones the MVP never sets:

`pending_verification`, `pending_approval`, `pending_payment`, `provisioning`, `trial`, `active`, `past_due`, `suspended`, `cancelled`, `purged`.

- `pending_verification`: the signup is registered, but the email is not verified. Nothing is reachable on a tenant host. Tenant resolution shows the neutral page (COR-02).
- `pending_approval`: verified, and waiting in the operator's approval queue (SIGN-12).
- `pending_payment`: verified (and approved, when required), waiting for the first payment.
- `provisioning`: the short technical state while the tenant database is created, migrated and seeded, and module seeding runs. Its sub-steps are in `core_tenants.provisioning_step`: `creating_database`, `migrating`, `seeding`, or `failed` (ADR-0008 §6.1, `state-machines.md` §1).
- `past_due`: a payment failed. The grace period runs (§3, R2).
- At the MVP, the operator creates `trial` or `active` tenants through `provisioning`, and suspends and reactivates them by hand. R2 (COR-08, COR-16) uses `past_due`, `cancelled` and `purged`, and SS uses the three `pending_*` states.
- Transitions, guards and timers: `state-machines.md` §1.

#### 5.3 Plan catalogue with public fields from day one

`core_plans` gets these columns in the MVP migration, so a public pricing page can read them later with no schema change:
- `is_public` (default `false`);
- `display_name` and `description` (translation keys, or JSON per locale);
- `price_minor`, `currency` and `billing_period` (`month`/`year`), nullable while billing is manual;
- `trial_days`;
- `sort_order`.

The entitlement and quota set stays in `core_plan_modules` and `core_plans.limits`. At the MVP these fields are only edited in the console and shown to operators.

#### 5.4 The Core billing contract

The Core `billing` package is the only way into tenant billing, for the console now and for the signup flow later:

| Operation | Purpose |
|---|---|
| `CreateCustomer(ctx, tenantID, billingContact)` | Register the tenant with the billing implementation |
| `StartSubscription(ctx, tenantID, planID, StartOptions{Trial bool})` | Start a subscription or a trial |
| `ChangePlan(ctx, tenantID, planID)` | Upgrade or downgrade (the proration rule comes with Q29) |
| `Cancel(ctx, tenantID, reason, atPeriodEnd bool)` | Cancel |
| `RecordInvoice(ctx, tenantID, Invoice)` / `RecordPayment(ctx, tenantID, Payment)` | Record an invoice or a payment. The MVP manual implementation records offline invoices and payments that the operator enters. |
| `HandleWebhook(ctx, provider, *web.Request)` | Verify the request, store it in `core_billing_events` (unique provider event ID), and emit normalised events. Unused at the MVP. |

- **Implementations:** manual or offline at the MVP, then an external provider (COR-11, Q40). The house tenant's Commerce comes only after the §3 criteria.
- Every implementation emits the same normalised events (`SubscriptionActivated`, `InvoicePaid`, `PaymentFailed`, `SubscriptionCancelled`), and only those drive the lifecycle.
- **The signup flow talks only to this contract.** It never calls a provider SDK or Commerce directly.

#### 5.5 Where the signup flow lives, and how `www.` and the apex map

**Recommended split.**
- **Marketing content is the house tenant's CMS.** The home page, product and feature pages, legal pages (platform terms, data processing agreement, sub-processors), and blog are CMS pages of the house tenant, edited by our staff in the normal back office.
- **The signup flow is Core.** The pricing page, signup, verification, plan choice, subdomain picker, checkout and status page are Core handlers and Inertia pages. They call only Core actions (`RegisterSignup`, `ProvisionTenant`), the Core plan catalogue, and the billing contract.
- The two sides link to each other by URL only. Core cannot import or call CMS (ADR-0005), and CMS has no special code for the house tenant (§2).
- The pricing page is Core, not a CMS page, because it must always match the plan records (SIGN-01), and a CMS "plan table" block would be house-only code in a module.
- Core pages reuse the house tenant's branding. Core reads the house tenant's `core_tenant_settings` inside `tenancy.Run` for the house tenant. This is Core code reading the `is_house` flag, which is allowed. The page copy lives in translation files keyed by English identifiers (ADR-0003).

**Host plan.**

| Host | Maps to | Mechanism |
|---|---|---|
| `<platform-domain>` (apex) | Permanent redirect to `https://www.<platform-domain>` (path kept) | A Core redirect route in an apex domain group (`routing.md#redirect-routes`, `routing.md#domain-routing`), or at the edge. The apex never serves a tenant. |
| `www.<platform-domain>` | **The house tenant's storefront**, as its primary custom domain in `core_tenant_domains`. CMS pages are served through the normal storefront host resolution. | Ordinary tenant resolution, plus Core domain routes for the paths below |
| `www.<platform-domain>/pricing`, `/signup/...` | **Core signup routes**: `pricing.show`, `signup.create`, `signup.store`, `signup.verify` (`/signup/verify/{token}`), `signup.plan` (`/signup/{signup}/plan`), `signup.subdomain` (`/signup/{signup}/subdomain`), `signup.checkout` (`/signup/{signup}/checkout`), `signup.show` (`/signup/{signup}`) | A `www.` domain group in `routes/web.go` that contains only these routes. Handlers in `handlers/signups`, `handlers/signupverifications`, `handlers/signupplans`, `handlers/signupsubdomains`, `handlers/signupcheckouts` and `handlers/pricing`. |
| `api.<platform-domain>/billing/webhooks/{provider}` | `billing.HandleWebhook` | A `Bare` route: no session, no CSRF |
| `app.<platform-domain>/t/{tenant}` | The new tenant's back office, where the owner lands (SIGN-07) | Existing |
| `admin.<platform-domain>` | The operator console, including the approval queue (SIGN-12) | §1. It never shares a session with `www.`. |

- `www`, the apex label, `admin`, `app`, `api`, `ingest`, `signup` and the other reserved words are in the reserved-slug list (COR-02), so no tenant can claim them.
- **Verification item C6:** a `www.` domain group that holds only `/pricing` and `/signup/...` must let every other `www.` path reach the storefront routes. `routing.md` says domain routes take precedence, but it does not say whether non-matching paths on that host fall through. Fallback: serve the signup flow on its own host, `signup.<platform-domain>`, linked from the house CMS. Nothing else changes.

The signup surface is **separate from the operator console**: a different host, no operator session, and no operator abilities.

#### 5.6 Abuse and safety hooks reserved now

| Hook | Reserved now (MVP) | Built in SS |
|---|---|---|
| Email verification | The `pending_verification` state. The owner's `users.email_verified_at` (`verification.md`). | Verification mail and route (SIGN-03) |
| Rate limiting per IP and per email | The limiter name `signup` (`rate-limiting.md`) | `middleware.ThrottlePerMinute(...)` keyed by IP and by email on signup, resend and subdomain checks (SIGN-11) |
| Reserved subdomains | `core_reserved_slugs` (P), seeded with `admin`, `app`, `api`, `www`, `ingest`, `signup`, `mail`, `support`, `status`… Checked by `ProvisionTenant` from the MVP (COR-02, COR-05). | The same rule in the subdomain picker (SIGN-05) |
| CAPTCHA | A `SIGNUP_CAPTCHA` setting, off by default | A custom validation rule that calls the provider (`validation.md`), on at launch (SIGN-11) |
| Fraud and manual approval | The `pending_approval` state, and a platform setting `signup_requires_approval` | The approval queue in the console, with risk signals (disposable email, IP velocity) stored on `core_signups`. SS launches with the switch on (SIGN-12). |

`core_signups` (P, SS) keeps the signup details and the audit of each signup: email, chosen plan, IP, risk flags, gate timestamps, decision and decider. It points to the pending `core_tenants` row while that row exists.

#### 5.7 Identity of the person who signs up

- The person who signs up becomes the **tenant owner**: a platform-level `staff` user, with an `owner` membership in the new tenant (D17). The membership is created by `ProvisionTenant`, not at signup. The user row is created at signup, unverified.
- If a staff user with that email already exists (an agency running several tenants), the signup asks them to sign in, and adds a membership instead of a second identity.
- This depends on **Q33**. If the product owner rejects the platform-level staff identity, signup and memberships change together.

#### 5.8 Phasing

| Extension point | MVP | R2 | SS |
|---|---|---|---|
| `ProvisionTenant` (single entry point, idempotency key, reserved-slug check) | **Built.** Console, templates and the house seeder call it. | Unchanged | Called by the `SignUpTenant` workflow after the gates |
| Lifecycle states in the enum | **All ten states in the enum.** `provisioning`, `trial`, `active` and `suspended` are used. | `past_due`, `cancelled` and `purged` used (COR-08, COR-16) | `pending_verification`, `pending_approval` and `pending_payment` used |
| Plan public fields | **Columns built**, edited by operators | Prices used by the billing contract (COR-10) | Read by `/pricing` (SIGN-01) |
| Billing contract | **Manual implementation**, called by the console | External provider (COR-10, COR-11) | Signup checkout calls `StartSubscription` (SIGN-06) |
| Reserved subdomains | **Built** | Unchanged | Subdomain picker (SIGN-05) |
| Email verification, rate limits, CAPTCHA | Reserved only (state, limiter name, setting) | Staff email verification and bot protection (ADM-09, ADM-11) | Built (SIGN-03, SIGN-11) |
| Manual-approval switch | Reserved only (state, setting) | — | Built (SIGN-12) |
| `RegisterSignup`, `core_signups`, signup routes | Not built (routes named in §5.5) | — | Built (SIGN-02 to SIGN-07) |
| Marketing site | House tenant's CMS on `www.` (COR-25), with the apex redirect | Unchanged | Links to `/pricing` and `/signup` |

### Domain map (proposed, pending registration)

The product name is **Corevia** (Q28). The domains below still need an availability and trademark check before registration. Until they are registered, staging uses a placeholder domain.

| Host | Role |
|---|---|
| `corevia.com` | Redirects permanently to `www.` |
| `www.corevia.com` | Marketing site (house tenant CMS), plus the Core `/pricing` and `/signup` routes (§5.5) |
| `admin.corevia.com` | Operator console (control plane) |
| `app.corevia.com/t/{tenant}` | Tenant back office |
| `api.corevia.com` | Public API and billing/payment webhooks |
| `{tenant}.<storefront-domain>` | Tenant storefronts and learner areas, on a **separate registrable domain**, for example `corevia.site` or `coreviasite.com` |
| `shop.client.example` | A tenant's custom domain, CNAME to the storefront domain |
| `corevia.vn` | Registered defensively for local trust; redirects to `corevia.com` (or serves a localised marketing site later) |

Why tenant storefronts live on a separate registrable domain (the same pattern as `github.io` next to `github.com`):
- **Cookie isolation.** Cookies for `admin.` and `app.` can never be sent to, or set by, pages whose content tenants control.
- **Phishing.** A malicious tenant cannot host look-alike pages under the platform's own domain.
- **TLS.** The storefront domain gets its own wildcard certificate, independent from the platform hosts.

Consequence for ADR-0004 §3: storefront host resolution matches `{tenant}.<storefront-domain>` and custom domains. The platform hosts on `corevia.com` are matched first and are never tenant hosts. The reserved-subdomain list still applies to the storefront domain.

## Options considered

### Option A: A super admin that edits every tenant's data directly, through an RLS bypass

The console connects with a `BYPASSRLS` role, or with a "platform" mode of the tenant scope, and lists and edits orders, payments and learners of any tenant.

| Dimension | Assessment |
|---|---|
| Complexity | Low at first: reuse module screens without a tenant filter |
| Cost | Low to build. High in risk and compliance. |
| Scalability | Cross-tenant queries scan the whole pool. Since ADR-0008 they would have to connect to every tenant database. |
| Security | Worst. One bug or one stolen operator session reads or changes everything. The RLS guarantee becomes optional. |

**Pros:** fastest support. **Cons:**
- contradicts ADR-0004 (fail closed, `app_runtime` is `NOBYPASSRLS`; since ADR-0008, per-tenant databases and roles) and ADR-0005 (Core would read module tables);
- breaks the processor role (Q13) and vision principle 3;
- every module screen would need a second, unscoped code path.

**Rejected.**

### Option B: A separate control-plane application or service

A second application (its own repository or binary, its own database for the registry) that manages tenants and calls the platform through an internal API.

| Dimension | Assessment |
|---|---|
| Complexity | High: a second deployable, an internal API for provisioning and entitlements, a second auth stack |
| Cost | Higher: another pipeline, deployment, database and on-call surface |
| Scalability | Good isolation of the control plane's availability from the data plane |
| Team familiarity | Low: the framework docs describe one application; tenancy plumbing would be duplicated |

**Pros:**
- the strongest blast-radius separation;
- it is the classic SaaS "control plane / data plane" split;
- the control plane could survive a broken data-plane deploy.

**Cons:**
- the tenant registry is read on every request (resolution, entitlements, status), so it would either be replicated into the data plane or called over the network on the hot path;
- provisioning becomes a distributed transaction;
- it doubles what a small team must run, for availability that a separate deployment of the same binary (Phase 2 `web-control`) already mostly gives.

**Rejected for now.** It is the extraction target if a separate platform team or hard availability requirements appear (ADR-0005 §9 criteria).

### Option C: A control plane inside the monolith, plus a house tenant (recommended)

The control plane is Platform Core code on its own host, with stricter session rules. The operator's business runs as an ordinary tenant. Tenant billing sits behind a Core contract that does not depend on Commerce.

| Dimension | Assessment |
|---|---|
| Complexity | Medium: a host group, operator middleware, an impersonation grant flow and metering |
| Cost | Low: same binary, same database, same pipeline |
| Scalability | The registry stays local and cached. Phase 2 gives the control plane its own deployment. |
| Security | Operators hold no tenant data access except impersonation. Per-tenant databases and roles stay unconditional (ADR-0008). |
| Team familiarity | High: same framework patterns as the rest of Core |

**Pros:**
- one code base;
- boundaries are enforced by the existing boundary test;
- dogfooding of CMS, Learning and later Ticketing and CRM, with no special paths;
- billing can evolve without touching the lifecycle.

**Cons:**
- a deploy that breaks Core breaks the control plane too (mitigated by expand/contract migrations and the Phase 2 deployment);
- tenant admins need a second login for the house portal until SSO exists;
- metering must be written by each module.

## Trade-off analysis

- **Separation vs simplicity.** The real risks are data access and availability of the provisioning and suspension levers, not code location. Option C handles data access by policy and per-tenant databases (ADR-0008), and availability by queue isolation (the `core` queue), Core-only writes and a separate Phase 2 deployment. Option B adds a network boundary that mainly protects against our own bad deploys. Expand/contract migrations and staged rollouts (ADR-0006) already address those.
- **Dogfooding vs coupling.** Using the house tenant for support, CRM, the marketing site and onboarding is low-risk: if Learning breaks, our onboarding academy is down, but no tenant is affected. Using it for **platform revenue** is high-coupling, so it waits behind explicit criteria.
- **Support speed vs least privilege.** A read-only, time-limited impersonation adds about a minute to a support case, and up to a day when the tenant requires approval. That is the price of being able to say "our staff cannot see your data without leaving a trace".

## Consequences

- Positive:
  - The operator's most important levers (provision, suspend, change plan) depend only on Core tables and the `core` queue.
  - No runtime path reaches several tenant databases (ADR-0008). Isolation tests stay a true statement about production.
  - The operator dogfoods CMS and Learning from the MVP, and Ticketing and CRM from R3, with no special code.
  - Tenant billing can start manual, move to an external provider, and maybe later to the house Commerce, without changing the lifecycle state machine.
- Negative / technical debt:
  - Operator MFA needs a TOTP dependency (C1), and session timeouts are application code.
  - Each module must publish its own usage meters. A module that forgets a meter shows zero, never wrong data from another tenant.
  - Tenant admins have two logins (back office and house portal) until SSO is designed.
  - The impersonation hand-off and session marking are hand-built on documented primitives and must be re-verified on framework upgrades (C2, C3).
- To revisit:
  - Extract the control plane into its own service if a separate platform team forms or if an availability target for the console exceeds what the shared deployment gives.
  - Move billing to the house Commerce when the §3 criteria hold.

## Feature-catalogue items affected

| ID | Effect of this ADR |
|---|---|
| COR-03 | Console on `admin.<platform-domain>`, operator identity (`kind = 'operator'`), MFA (MVP), short sessions, optional IP allow-list, platform audit |
| COR-04 | Entitlements stay platform-level Core data, managed only in the control plane. Plans get public-facing fields from the MVP (§5.3) |
| COR-05 | Provisioning goes through the single idempotent action `ProvisionTenant` (§5.1). It writes central Core tables and starts the `ProvisionTenantDatabase` workflow, which creates, migrates and seeds the tenant database (ADR-0008 §6.1), then emits `TenantProvisioned`. Module seeding is asynchronous and idempotent, with a per-module readiness flag |
| COR-08 | The lifecycle gains the `past_due`, `pending_verification`, `pending_approval` and `pending_payment` states (§5.2). It reacts to normalised billing events. The house tenant is exempt from automatic transitions (see `state-machines.md`) |
| COR-09, COR-20 | Read only from `core_tenant_usage`, written by modules |
| COR-10, COR-11 | Behind a Core billing contract. First provider is external. House Commerce only after the switch criteria |
| COR-12 | Platform roles as in `roles-and-permissions.md` |
| COR-13 | Staff-only, read-only by default, signed single-use hand-off, consent per tenant setting, deny list |
| COR-15 | An operator-started export is delivered to the tenant owner, not the operator |
| COR-16 | Purge runs as a per-tenant system workflow that ends with `DROP DATABASE` for the tenant database (ADR-0008 §6.3), never with runtime access to other tenants |
| COR-25 | The house tenant (§2): seeded through `ProvisionTenant`, internal plan, marketing site on `www.` with the apex redirect |
| COR-26 | Aggregated platform metrics (§4(a)), the only cross-tenant read path besides impersonation |
| SIGN-01 to SIGN-12 (replace COR-24) | Self-service signup, delivered last (wave SS). They reuse the extension points of §5: the lifecycle gates and `ProvisionTenant`, the plan public fields, the billing contract, Core signup routes on `www.` with the house CMS for marketing content, and the abuse hooks |
| ADM-03 | The tenant audit log shows every operator action, including impersonation |
| ADM-09 | Operator MFA moved to COR-03 (MVP). Staff MFA stays R2 |

## Verification items (not documented by the framework)

| # | Item | Proposed fallback |
|---|---|---|
| C1 | **Operator MFA (MVP, COR-03).** The installed docs (v0.1.1) have no MFA, TOTP or WebAuthn feature. I searched every guide: only `encryption.md` touches the topic, showing an encrypted field for two-factor recovery codes. A TOTP library (RFC 6238) is a new dependency, to approve in the COR-03 design. The flow is app code: a second sign-in step before the session is marked as fully authenticated. | Until a library is approved: one-time codes sent by email to the operator's address (6 digits, 5-minute expiry, single use, throttled), stored hashed. This is weaker than TOTP, so the IP allow-list is turned on while it is in use. |
| C6 | A `www.` domain group with only `/pricing` and `/signup/...` lets all other `www.` paths fall through to storefront resolution for the house tenant (`routing.md#domain-routing` does not say) | Serve the signup flow on `signup.<platform-domain>` (§5.5) |
| C2 | `auth.Login(r, &user, false)` called from a signed-URL handler on `app.` establishes a normal back-office session, and a session value set in the same request (the grant ID) survives `Login`'s session regeneration | Store the grant ID after `Login` in a second redirect step, or key the grant by the new session ID |
| C3 | `r.Session().Invalidate()` ends the impersonated session without touching the target user's remember-me cookies or other sessions | End impersonation by expiring the grant only, and let the `Impersonation` middleware reject the session on its next request |
| C4 | The `admin.` domain group coexists with `TrustHosts{Hosts: []string{"*"}}` (ADR-0004 §3) and with custom-domain storefront resolution | Resolve the admin host in the same host middleware as the storefront, before any tenant lookup |
| C5 | The custom `Users` provider can tell which surface (host) a login comes from (`FindForLogin(ctx, email)` receives a context, but whether that context exposes the request host is not documented) | Separate login handlers per host, which pass the expected `kind` into the context before calling `auth.Attempt`, plus the post-load `kind` check described in §1 |

## Open decisions for the product owner

1. Name decided: Corevia. Still open: check availability, then register `corevia.com`, `corevia.vn` and a separate storefront domain (see "Domain map").
2. Operator MFA in the MVP: decided (COR-03). Still open: approve a TOTP library, or accept the email-code fallback (C1).
3. Approve the house tenant and its first uses: marketing site (CMS) and onboarding academy (Learning) from the MVP modules, and support (Ticketing) and sales (CRM) from R3.
4. Q35: impersonation consent defaults (`reason_only` for standard plans, `approval_required` for enterprise tenants and tenants on a dedicated cluster), read-only by default, 60 minutes default and 4 hours maximum.
5. Q30, together with Q29: choose the first external billing provider for R2. Agree that house Commerce billing waits for the six criteria in §3.
6. COR-15: an operator-started export goes to the tenant owner, not to the operator.
7. Whether single sign-on from a tenant back office into the house support and academy portals is wanted. Until then, tenant admins use a second, end-user login.
8. Self-service signup (§5): approval before payment, the slug hold time, the expiry of unverified signups, the starting reserved-subdomain list, and Q39 (trial with or without a card).

## Action items

1. [ ] Product manager: reflect the catalogue changes listed above (COR-03, COR-08, COR-13, COR-15, ADM-09), and add the house tenant to the vision and the glossary.
2. [ ] COR-03 architecture: the operator route group, `OperatorSession`, MFA (resolve C1), the IP allow-list, the platform audit, and C4 and C5.
3. [ ] COR-05 architecture: the `TenantProvisioned` event, module readiness, and the idempotent seeding listeners.
4. [ ] Boundary test: forbid `is_house` / `IsHouse` under `modules/`.
5. [ ] COR-13 architecture (R2): the grant flow, resolving C2 and C3.
6. [ ] R2: a billing-provider ADR before COR-10.
7. [ ] MVP (COR-04, COR-05, COR-01): build the cheap self-service hooks from §5.8. These are the full lifecycle enum, the plan public fields, `ProvisionTenant` with its idempotency key, `core_reserved_slugs`, and the manual billing implementation behind the `billing` functions.
