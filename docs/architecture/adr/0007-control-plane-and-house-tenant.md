# ADR-0007: Control plane on a central domain, and the house tenant

- Status: proposed
- Date: 2026-12-03
- Deciders: product owner, tech lead
- Related: ADR-0004 (tenancy), ADR-0005 (modules), ADR-0006 (deployment). Catalogue: COR-03, COR-04, COR-05, COR-08, COR-09, COR-10, COR-11, COR-12, COR-13, COR-15, COR-16, COR-20, COR-24, ADM-03, ADM-09. Questions: Q13, Q28, Q29, Q30, Q33, Q35, Q36. Decisions: D14, D17, D20.
- Companion documents: `docs/architecture/domain-model.md`, `docs/architecture/roles-and-permissions.md`, `docs/architecture/state-machines.md`

## Context

The product owner asked two questions:
1. Should the platform operator (the super admin) have its own central domain, managed separately from the tenants?
2. Should the operator **use the platform's own modules** (orders, payments, tickets, courses…) to run its own SaaS business?

What is already decided and constrains the answer:
- ADR-0004 §3 already reserves `admin.<platform-domain>` for the "platform admin" surface: no tenant, platform tables only. ADR-0006 routes `admin.` to the `web-backoffice` role.
- ADR-0004 §2: the runtime database role `app_runtime` is `NOBYPASSRLS`. Every tenant-owned table has a fail-closed RLS policy. Only the migrator role bypasses RLS, and only the deploy step holds its URL.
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
| **Control plane** (operator console) | `admin.<platform-domain>` | Platform operators only | Platform-level tables only (`core_tenants`, `core_tenant_domains`, `core_plans`, `core_tenant_modules`, `core_tenant_usage`, `core_platform_audit`, `core_impersonation_grants`, and the billing tables from R2) |
| Tenant back office | `app.<platform-domain>/t/{tenant}/...` | Tenant staff, by membership | The tenant's own data, inside `tenancy.Run` |
| Tenant storefront and learner area | `{tenant}.<platform-domain>` or a custom domain | Guests, customers, learners | The tenant's own data, inside `tenancy.Run` |
| Public API | `api.<platform-domain>` | API credentials of one tenant | The tenant's own data |

The control plane holds:
- the tenant registry and the tenant lifecycle (COR-05, COR-08);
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
- **Provisioning only writes Core tables**, in one transaction, and then dispatches the Core event `TenantProvisioned{TenantID, Modules}`. Each entitled module seeds its own defaults in a queued listener that is idempotent (keyed by the tenant) and reports back through a Core contract (`core_tenant_modules.ready_at`). A failing module listener leaves that module "not ready" for that tenant. It does not roll back or block the tenant, and the other modules are unaffected.
- **Suspension, reactivation and plan changes only write Core tables.** Modules learn about them through `RequireModule` and the tenant status check in `tenancy.Scope`, which read Core tables (cached per tenant). No module code has to run for a suspension to take effect.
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
| Re-authentication for dangerous actions | Purge, silo move, a write-scope impersonation grant and changing operator roles ask for the password and a fresh TOTP code (valid for 5 minutes). | Application code |
| Login throttling | Rate limit on failed attempts, keyed by email and IP | `authentication.md#throttling-login-attempts` |
| Audit | Every non-GET operator request writes `core_platform_audit` (operator, action, target tenant, IP, user agent) | Application code |

**Operator MFA is recommended for the MVP**, not for R2 as ADM-09 says today. The MVP console can create and reconfigure every tenant, so it is the most valuable account on the platform from day one. This is a product decision (see "Open decisions").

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
- **Isolation is the same as for everyone else.** The house tenant's data is under RLS. Operators reach it as *staff members of the house tenant* on `app.<domain>/t/<house>`, with their staff identity, never through the control plane.
- **Tenant admins as house customers.** In the house tenant, a customer tenant's admin is a Contact (and, with CRM, an organisation linked to the customer tenant). A tenant admin who opens a support ticket or takes an onboarding course uses an end-user account of the house tenant. That is a second login (D17, Q33(a)). Single sign-on from a tenant back office into the house portal is a later option (open decision).
- **Linking house records to customer tenants** (for example a ticket that is about tenant `acme`) uses an external reference on the house tenant's Contact or organisation (`platform_tenant_id`). It is filled through the house tenant's ordinary integration surfaces: import at first, then the public API and webhooks (COR-21, COR-22). Core never writes into module tables of the house tenant, because Core cannot import modules (ADR-0005).
- **Data roles.** For the house tenant's data, our company is the **controller**, not a processor. The house tenant's privacy notice is our own.

### 3. Tenant billing sits behind a Core billing contract, not on Commerce orders

**MVP (D14).** Billing is manual. The operator assigns a plan in the console, invoices outside the system, and moves the tenant through the lifecycle by hand. Core stores `core_tenants.billing_mode = 'manual'`. No billing code and no abstraction exist at the MVP, because there is only one (manual) implementation (principle 3 in `overview.md`).

**R2 (COR-10, COR-11).** Core introduces a **billing contract** when the second implementation arrives:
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
- Modules write their own meters through a Core metering function, called from their own listeners or from a per-tenant job that runs inside `tenancy.Run` (ADR-0004: a scheduled `OnOneRunner` task fans out one job per tenant, `scheduling.md#running-on-one-runner`). Core never reads module tables, and no process needs to bypass RLS.
- The table holds aggregates only: no names, emails, addresses, order lines or payment details.
- The control plane, the operator dashboard (COR-20) and quotas (COR-09) read only this table.

**(b) Support access through audited impersonation (R2, COR-13).**
- **Who:** a platform role that has the `impersonate` permission (support or owner, see `roles-and-permissions.md`).
- **What:** one named back-office staff user of one tenant. End users (customers and learners) are never impersonated: their data is reached, if at all, through the tenant's staff screens during a staff impersonation.
- **Reason and time limit:** a reason is required (free text plus a ticket reference). The default duration is 60 minutes and the maximum is 4 hours (proposals).
- **Scope:** **read-only by default**. Every non-GET request is refused during a read-only impersonation. A write scope needs a stronger reason and, when the tenant requires approval, the tenant's approval for write access.
- **Consent (Q35):** a tenant setting `impersonation_policy` with the values `reason_only` (the default for standard plans) or `approval_required` (the default for enterprise and silo tenants). With `approval_required`, a tenant owner or admin approves or rejects the request in the back office. The request expires when nobody answers within 24 hours.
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
- **The tenant's data is read inside `tenancy.Run` for that tenant, under RLS**, exactly as for the real user. Impersonation adds no bypass.

**Why only these two paths:**
- **Processor role (Q13).** For tenant data we act only on the tenant's documented instructions. A console that browses or edits any tenant's orders, payments or learners turns every operator into a standing data user. That is hard to justify in the processing agreement and under Vietnam's personal data rules.
- **RLS bypass risk.** A super-admin path that reads tenant tables needs either a `BYPASSRLS` runtime role or queries that skip the tenant scope. Either way, one bug or one stolen operator session exposes every tenant at once. The fail-closed guarantee of ADR-0004, and the schema guard and `AssertIsolated` tests, would then no longer describe the real system.
- **Least privilege.** Metrics need aggregates, not rows. Support needs one tenant's screens for one hour, with the tenant's knowledge, not standing access to everyone.
- **Trust as a product feature.** Vision principle 3 already promises "audited, time-limited impersonation". This ADR makes it the only way in.

**System operations are not "operator access".** Provisioning, export (COR-15), purge (COR-16) and the per-tenant metering jobs run as system jobs inside `tenancy.Run` for one tenant, under RLS. They do not show tenant rows to operators. An export started by the operator at offboarding is delivered to the tenant owner, not to the operator (a change to COR-15, see "Open decisions").

## Options considered

### Option A: A super admin that edits every tenant's data directly, through an RLS bypass

The console connects with a `BYPASSRLS` role, or with a "platform" mode of the tenant scope, and lists and edits orders, payments and learners of any tenant.

| Dimension | Assessment |
|---|---|
| Complexity | Low at first: reuse module screens without a tenant filter |
| Cost | Low to build. High in risk and compliance. |
| Scalability | Cross-tenant queries scan the whole pool. They do not work for silo tenants without connecting to every silo. |
| Security | Worst. One bug or one stolen operator session reads or changes everything. The RLS guarantee becomes optional. |

**Pros:** fastest support. **Cons:**
- contradicts ADR-0004 (fail closed, `app_runtime` is `NOBYPASSRLS`) and ADR-0005 (Core would read module tables);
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
| Security | Operators hold no tenant data access except impersonation. RLS stays unconditional. |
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

- **Separation vs simplicity.** The real risks are data access and availability of the provisioning and suspension levers, not code location. Option C handles data access by policy and RLS, and availability by queue isolation (the `core` queue), Core-only writes and a separate Phase 2 deployment. Option B adds a network boundary that mainly protects against our own bad deploys. Expand/contract migrations and staged rollouts (ADR-0006) already address those.
- **Dogfooding vs coupling.** Using the house tenant for support, CRM, the marketing site and onboarding is low-risk: if Learning breaks, our onboarding academy is down, but no tenant is affected. Using it for **platform revenue** is high-coupling, so it waits behind explicit criteria.
- **Support speed vs least privilege.** A read-only, time-limited impersonation adds about a minute to a support case, and up to a day when the tenant requires approval. That is the price of being able to say "our staff cannot see your data without leaving a trace".

## Consequences

- Positive:
  - The operator's most important levers (provision, suspend, change plan) depend only on Core tables and the `core` queue.
  - No runtime path bypasses RLS. Isolation tests stay a true statement about production.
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
| COR-03 | Console on `admin.<platform-domain>`, operator identity (`kind = 'operator'`), MFA (proposed for MVP), short sessions, optional IP allow-list, platform audit |
| COR-04 | Entitlements stay platform-level Core data, managed only in the control plane |
| COR-05 | Provisioning writes Core tables only, plus a `TenantProvisioned` event. Module seeding is asynchronous and idempotent, with a per-module readiness flag |
| COR-08 | The lifecycle gains a `past_due` state, and reacts to normalised billing events. The house tenant is exempt from automatic transitions (see `state-machines.md`) |
| COR-09, COR-20 | Read only from `core_tenant_usage`, written by modules |
| COR-10, COR-11 | Behind a Core billing contract. First provider is external. House Commerce only after the switch criteria |
| COR-12 | Platform roles as in `roles-and-permissions.md` |
| COR-13 | Staff-only, read-only by default, signed single-use hand-off, consent per tenant setting, deny list |
| COR-15 | An operator-started export is delivered to the tenant owner, not the operator |
| COR-16 | Purge runs as a per-tenant system workflow under RLS, never with a bypass role |
| COR-24 | The marketing site and the sign-up form are the house tenant's CMS pages |
| ADM-03 | The tenant audit log shows every operator action, including impersonation |
| ADM-09 | Operator MFA proposed for the MVP. Staff MFA stays R2 |

## Verification items (not documented by the framework)

| # | Item | Proposed fallback |
|---|---|---|
| C1 | A TOTP library (RFC 6238) fits the stack. The framework has no MFA, only encrypted fields for secrets and recovery codes (`encryption.md`). New dependency, to approve in the COR-03 design. | Email one-time codes for operators until a library is approved (weaker, but better than none) |
| C2 | `auth.Login(r, &user, false)` called from a signed-URL handler on `app.` establishes a normal back-office session, and a session value set in the same request (the grant ID) survives `Login`'s session regeneration | Store the grant ID after `Login` in a second redirect step, or key the grant by the new session ID |
| C3 | `r.Session().Invalidate()` ends the impersonated session without touching the target user's remember-me cookies or other sessions | End impersonation by expiring the grant only, and let the `Impersonation` middleware reject the session on its next request |
| C4 | The `admin.` domain group coexists with `TrustHosts{Hosts: []string{"*"}}` (ADR-0004 §3) and with custom-domain storefront resolution | Resolve the admin host in the same host middleware as the storefront, before any tenant lookup |
| C5 | The custom `Users` provider can tell which surface (host) a login comes from (`FindForLogin(ctx, email)` receives a context, but whether that context exposes the request host is not documented) | Separate login handlers per host, which pass the expected `kind` into the context before calling `auth.Attempt`, plus the post-load `kind` check described in §1 |

## Open decisions for the product owner

1. Approve the central control-plane host (`admin.<platform-domain>`). This depends on Q28 (platform domain).
2. Make operator MFA part of the MVP (COR-03), instead of R2 (ADM-09).
3. Approve the house tenant and its first uses: marketing site (CMS) and onboarding academy (Learning) from the MVP modules, and support (Ticketing) and sales (CRM) from R3.
4. Q35: impersonation consent defaults (`reason_only` for standard plans, `approval_required` for enterprise and silo tenants), read-only by default, 60 minutes default and 4 hours maximum.
5. Q30, together with Q29: choose the first external billing provider for R2. Agree that house Commerce billing waits for the six criteria in §3.
6. COR-15: an operator-started export goes to the tenant owner, not to the operator.
7. Whether single sign-on from a tenant back office into the house support and academy portals is wanted. Until then, tenant admins use a second, end-user login.

## Action items

1. [ ] Product manager: reflect the catalogue changes listed above (COR-03, COR-08, COR-13, COR-15, ADM-09), and add the house tenant to the vision and the glossary.
2. [ ] COR-03 architecture: the operator route group, `OperatorSession`, MFA (resolve C1), the IP allow-list, the platform audit, and C4 and C5.
3. [ ] COR-05 architecture: the `TenantProvisioned` event, module readiness, and the idempotent seeding listeners.
4. [ ] Boundary test: forbid `is_house` / `IsHouse` under `modules/`.
5. [ ] COR-13 architecture (R2): the grant flow, resolving C2 and C3.
6. [ ] R2: a billing-provider ADR before COR-10.
