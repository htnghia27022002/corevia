# Roles and permissions

- Status: draft (living document). **This is the single roles and permissions document** for the platform. It covers both the mechanism and the matrices. The product docs point here instead of keeping their own copy.
- Date: 2026-12-03
- Based on: ADR-0004, ADR-0005, ADR-0007, ADR-0008 (accepted), ADR-0009 (accepted 2026-12-03; its rows are marked), `domain-model.md` §3.2. Framework: `authorization.md`, `authentication.md`, `middleware.md`.
- Catalogue: COR-03, COR-12, COR-13, ADM-01, ADM-02, ADM-09, PLT-07, PLT-08, COR-21. Decisions: D7, D17 (Q33 open).

## 1. How a request is authorised (in order)

Each layer answers before the next one runs. A request that fails an earlier layer never reaches a role check.

| # | Layer | Mechanism | Failure |
|---|---|---|---|
| 1 | **Surface** (host) | Domain route groups for `admin.`, `app.`, `api.` and `www.` (`routing.md#domain-routing`). The storefront host resolver runs for every other host (ADR-0004 §3). | Unknown host: `404` |
| 2 | **Authentication and identity kind** | `auth.Session[models.User]` on web routes, `auth.Via(...)` request guard on API routes (`authentication.md`). Operators and staff are loaded from the central database; on storefront hosts the tenant's database is bound first (`tenancy.ResolveHost`, ADR-0008 §2.3), so end users are loaded from that tenant's database. A route middleware checks `users.kind` and the session `realm` for the surface: `operator` on `admin.`, `staff` on `app.`, `end_user` of the resolved tenant on storefront hosts (ADR-0008 §3.3). | Guest: redirect to the surface's login. Wrong kind: `404` |
| 3 | **Tenant and membership** | `tenancy.Scope` resolves the tenant (path `{tenant}` on `app.`, host on storefronts, credential on `api.`) and binds the tenant's database (`tenancy.Run`, ADR-0008 §2.3). On `app.` it first loads the `active` membership from the central database into the context. The tenant status is checked too: suspended means read-only, and cancelled or purged means closed (`state-machines.md` §1). | No membership: `404` (it hides whether the tenant exists) |
| 4 | **Entitlement** | `RequireModule{Module: "commerce"}` (or `"commerce.shipping"`) on each module's route groups (ADR-0005 §7). Jobs and queued listeners check the same entitlement (`ShouldQueue`, `tenancy.Job`). | `404`. The module is invisible, not forbidden (vision principle 2). |
| 5 | **Role ability** | `auth.Authorize(r, policies.X(...))` in the handler, or the form's `Authorize` method (`authorization.md#checking-abilities`, `#authorizing-a-form`) | `403`, or `404` through `auth.DenyAsNotFound()` where existence must stay hidden |
| 6 | **Record scope** | Route models load from the bound tenant database (`model.FromRoute`), so another tenant's record does not exist there (ADR-0008 §3.5), plus ownership rules (a customer sees only their own orders) | `404` |

**Entitlements gate modules before roles are checked.** That gives three results:
- a role never grants anything in a module that the tenant's plan does not include;
- the role editor (PLT-07) lists only the permissions of entitled modules;
- downgrading a plan removes access at once, without touching any role.

## 2. Mapping roles onto `auth.Ability`

Facts from `authorization.md`:
- A policy is a function that returns `auth.Ability[models.User]`.
- `auth.Allow`, `auth.Deny`, `auth.DenyAsNotFound` and `auth.DenyWithStatus` decide.
- An ability that needs the database takes `ctx` first.
- A wrapper such as `orAdmin` can allow an action before the wrapped ability runs.
- Abilities are shared with Inertia pages through `share` (`auth.permissions.*`).
- There is **one user type**. Roles are data that abilities check (`authentication.md#the-session-middleware`).

Design:
1. **Permissions are named per action**: `<module>.<resource>.<action>`, for example `commerce.orders.view`, `commerce.orders.update`, `commerce.refunds.create`, `learning.courses.update`, `assessment.attempts.grade` or `core.staff.manage`. The catalogue of permissions is Go code in each module (and in Core), next to the models.
2. **Roles are named sets of permissions.** In the MVP and R2 they are Go constants (predefined roles, PLT-07). Custom roles (PLT-08, R3+) move the role-to-permission map into `core_roles` and `core_role_permissions` (T). Call sites do not change.
3. **Every ability is written per action from the first feature**, even in the MVP where every staff member is an admin. Example, in `modules/commerce/internal/models/order.go`:

```go
func UpdateOrder(ctx context.Context, order *Order) auth.Ability[models.User] {
	return func(user *models.User) error {
		return tenancy.Permit(ctx, user, "commerce.orders.update")
	}
}
```

   `tenancy.Permit` (Core) reads the membership that `tenancy.Scope` placed in the context. It denies with `auth.DenyAsNotFound()` when there is no membership. It allows `owner` and `admin` for everything, as the documented `orAdmin` wrapper does. Otherwise it checks the role's permission set. In the MVP, the role set is `{owner, admin}`, so the helper allows every member. In R2, the role map fills in, and no handler or ability changes.
4. **Record rules** stay in the ability. Examples:
   - an instructor may grade only attempts of quizzes in courses they teach (R2, LRN-11);
   - a customer may view only their own order (`order.ContactID == user.ContactID`).
5. **Platform abilities** are Core policies (`policies` next to the Core models). They check `user.Kind == operator` and the `platform_role`. They never consult tenant memberships.
6. **Sharing with pages:** the back-office `share` function adds `auth.permissions` for the current tenant (a flat map of permission keys to booleans, filtered by entitlements), so that the UI hides what the user cannot do. Handlers still authorise every action (`authorization.md#sharing-abilities-with-inertia`).
7. **Code outside handlers** (jobs, listeners, commands) calls the ability with the acting user when an action is done on a user's behalf (`authorization.md#checking-types-other-than-users`). System jobs (fulfilment, expiry) do not use abilities. They act as the system and record `actor = system` in history and audit.
8. **API keys (R3+, COR-21).** A request guard must return a `*models.User` (`authentication.md#stateless-authentication`). Proposal: each key acts as the staff user who created it, and its scopes are a subset of that user's permissions, checked by `tenancy.Permit` as an extra filter. Revisit in the COR-21 design.

## 3. Platform roles (control plane, `admin.<platform-domain>`)

MVP: a single operator role with full access (COR-03). R2: the roles below (COR-12). Every operator needs MFA (ADR-0007 §1). Actions marked "re-auth" also ask for the password and a fresh TOTP code.

| Capability | owner | operator | support | billing | read_only |
|---|---|---|---|---|---|
| View the tenant registry, status, plan and domains | ✓ | ✓ | ✓ | ✓ | ✓ |
| Create and provision a tenant (`ProvisionTenant`) | ✓ | ✓ | – | – | – |
| Change a tenant's plan or entitlements, override quotas | ✓ | ✓ | – | ✓ (plan only) | – |
| Suspend or reactivate a tenant | ✓ | ✓ | – | ✓ (billing reasons only) | – |
| Cancel a tenant | ✓ | ✓ | – | ✓ | – |
| Purge a tenant (re-auth) | ✓ | – | – | – | – |
| Move a tenant's database to another or a dedicated cluster (re-auth, COR-23, ADR-0008 §7.3) | ✓ | ✓ | – | – | – |
| Manage tenant domains and TLS status | ✓ | ✓ | ✓ (view, retry verification) | – | – |
| Manage the plan catalogue (including public fields) | ✓ | – | – | ✓ | – |
| Billing records: subscriptions, invoices, manual payments | ✓ | – | – | ✓ | – |
| Platform usage and metrics (aggregates only) | ✓ | ✓ | ✓ | ✓ | ✓ |
| Platform health: queues, failed jobs and workflow runs | ✓ | ✓ | ✓ (view) | – | ✓ (view) |
| Request a **read** impersonation | ✓ | – | ✓ | – | – |
| Request a **write** impersonation (re-auth) | ✓ | – | ✓ (with tenant approval when required) | – | – |
| View the platform audit log | ✓ | ✓ | own entries | own entries | – |
| Manage operator accounts and platform roles (re-auth) | ✓ | – | – | – | – |
| Approve or reject self-service signups in `pending_approval` (SS, SIGN-12) | ✓ | ✓ | – | – | – |
| Turn the manual-approval switch on or off (SS, SIGN-12) (re-auth) | ✓ | – | – | – | – |
| Edit platform settings (reserved slugs, signup switches) | ✓ | – | – | – | – |
| *Amended by ADR-0009 (accepted 2026-12-03; first recorded as proposed the same day), COR-28 to COR-34:* | | | | | |
| View a tenant's infrastructure: profile, lanes, queue states, backlog, metrics, failed-job index, storage usage and location (counts, states, timings, reason codes only) | ✓ | ✓ | ✓ | – | ✓ |
| Edit plan infrastructure defaults (`core_plan_infra`) | ✓ | ✓ | – | – | – |
| Set or clear a tenant infrastructure override (reason required, within platform ceilings) | ✓ | ✓ | – | – | – |
| Pause or resume a tenant's queues; close a tripped breaker early | ✓ | ✓ | – | – | – |
| Retry one failed job or workflow run of a tenant | ✓ | ✓ | ✓ | – | – |
| Bulk retry, forget or flush a tenant's failed jobs; cancel a tenant's workflow run | ✓ | ✓ | – | – | – |
| Register a queue lane, change its status | ✓ | ✓ | – | – | – |
| Move a tenant's module to another lane (COR-33) | ✓ | ✓ | – | – | – |
| Move a tenant to another storage location (COR-34); confirm deletion of the old copy (re-auth) | ✓ | ✓ (move) / – (confirm deletion) | – | – | – |

The ADR-0009 rows add no access to tenant data: no screen shows job payloads, error texts, workflow inputs or outputs, or file names and contents (D21). Every action writes `core_platform_audit` with before and after values.

No platform role can read or change tenant business data (orders, payments, learners, content) from the control plane. Impersonation is the only way in (ADR-0007 §4).

### 3.1 Impersonation rules (R2, COR-13)

| Rule | Value |
|---|---|
| Who | Platform roles `owner` and `support` |
| Target | One named, `active` staff membership of one tenant. Never an end user, and never an operator. |
| Reason | Required (text plus a ticket reference) |
| Duration | Default 60 minutes, maximum 4 hours. It cannot be extended: a new grant is needed. |
| Scope | `read` by default: every non-GET request is refused. `write` needs re-auth, and tenant approval when the tenant's policy says so. |
| Consent (Q35) | Tenant setting `impersonation_policy`: `reason_only` (standard plans) or `approval_required` (enterprise tenants and tenants on a dedicated cluster). A request waits up to 24 hours for approval by the tenant `owner` or an `admin`. |
| Never allowed | Changing passwords, MFA or email. Managing API keys or webhooks. Viewing or changing payment-provider credentials. Changing memberships or the owner. Data export. Deleting or cancelling the tenant. Approving another impersonation. |
| Effective permissions | The **intersection** of the target user's permissions, the grant's scope and the deny list above |
| Visibility | A banner for the whole session. Entries in the tenant audit log (ADM-03) and the platform audit. An email to the tenant owner when a session starts (proposal). |
| Ending | Expiry, the operator ending it, the tenant owner revoking it, or the target user's membership being deactivated |
| Mechanism | Signed single-use hand-off and session marker (ADR-0007 §4, verification items C2 and C3) |

`tenancy.Permit` applies the deny list and the scope whenever the session carries an impersonation grant, so module abilities need no impersonation-specific code.

## 4. Tenant roles (back office `app.<platform-domain>/t/{tenant}` and storefront)

### 4.1 Roles

| Role | Kind | Release | Notes |
|---|---|---|---|
| `owner` | staff membership | MVP | Exactly one per tenant. The first admin, invited at provisioning, or the person who signs up in SS (SIGN-07, ADR-0007 §5.7). Everything `admin` can do, plus the owner-only rows below. |
| `admin` | staff membership | MVP | Full access to every entitled module (D7) |
| `content_editor` | staff membership | R2 | CMS, and product and course marketing content |
| `order_support` | staff membership | R2 | Orders, customers, manual enrollments, returns |
| `warehouse` | staff membership | R2 | Stock, receiving, picking, packing, shipments (needs `commerce.warehouse` or `commerce.shipping`) |
| `accountant` | staff membership | R2 | Payments, refunds, reconciliation, tax, invoices, exports |
| `instructor` | staff membership | R2 | Own courses and questions, own learners, grading of own quizzes (LRN-11) |
| `grader` | staff membership | R2 | Grading queue only (ASM-10), for the quizzes they are assigned to |
| customer | end user | MVP | Storefront account (CUS-01) |
| learner | end user | MVP | The same end-user account, with enrollments or attempt grants. Not a separate login. |
| Later: `sales_rep` (CRM), `support_agent` (Ticketing), `dispatcher`, `driver` (TMS) | staff membership | R3+ | Defined with their modules |

A staff user may hold **one role per tenant** in R2 (simplest to explain and audit). Several roles per membership come with custom roles (PLT-08) if needed. *(Assumption, product manager to confirm.)*

### 4.2 Permission matrix (R2 target; in the MVP only `owner` and `admin` exist)

Legend: ✓ full, V view only, O own records only (assigned, authored or taught), – none. A row disappears when its module or sub-entitlement is not entitled.

| Capability (permission prefix) | owner | admin | content_editor | order_support | warehouse | accountant | instructor | grader |
|---|---|---|---|---|---|---|---|---|
| **Core** | | | | | | | | |
| Tenant settings, branding, locales (`core.settings`) | ✓ | ✓ | V | – | – | V | – | – |
| Staff invitations and roles (`core.staff`) | ✓ | ✓ (not owner or admins) | – | – | – | – | – | – |
| Transfer ownership, cancel the tenant, impersonation policy | ✓ | – | – | – | – | – | – | – |
| Plan, usage and tenant invoices (`core.billing`) | ✓ | V | – | – | – | V | – | – |
| Usage page: storage against quota, file limits, "background work queued" notice (`core.usage`, amended by ADR-0009 (accepted 2026-12-03), COR-30) | ✓ | ✓ | V | V | V | V | – | – |
| Contacts list and profile (`core.contacts`) | ✓ | ✓ | – | ✓ | – | V | O (own learners) | – |
| Audit log (`core.audit`) | ✓ | ✓ | – | – | – | V | – | – |
| Exports (`core.exports`) | ✓ | ✓ | – | ✓ (orders, customers) | ✓ (stock) | ✓ | O (own course results) | – |
| API keys and webhooks (`core.api`, R3+) | ✓ | ✓ | – | – | – | – | – | – |
| Approve or reject an operator impersonation request | ✓ | ✓ | – | – | – | – | – | – |
| **Commerce: catalog** | | | | | | | | |
| Products, categories, images (`commerce.products`) | ✓ | ✓ | ✓ (content fields) | V | V | V | – | – |
| Prices (`commerce.prices`) | ✓ | ✓ | – | – | – | ✓ | – | – |
| Reviews moderation (`commerce.reviews`) | ✓ | ✓ | ✓ | ✓ | – | – | O (own courses) | – |
| **Commerce: orders and payments** | | | | | | | | |
| Orders: view (`commerce.orders.view`) | ✓ | ✓ | – | ✓ | ✓ (physical lines) | ✓ | – | – |
| Orders: change status, cancel, notes (`commerce.orders.update`) | ✓ | ✓ | – | ✓ | – | – | – | – |
| Payments: view (`commerce.payments.view`) | ✓ | ✓ | – | V | – | ✓ | – | – |
| Refunds (`commerce.refunds.create`) | ✓ | ✓ | – | request only | – | ✓ | – | – |
| Payment-provider credentials (`commerce.providers`) | ✓ | ✓ | – | – | – | – | – | – |
| Tax and invoices (`commerce.tax`) | ✓ | ✓ | – | – | – | ✓ | – | – |
| **Commerce: warehouse and shipping** (sub-entitlements) | | | | | | | | |
| Stock levels and movements (`commerce.stock.view`) | ✓ | ✓ | – | V | ✓ | V | – | – |
| Stock adjustments and receiving (`commerce.stock.update`) | ✓ | ✓ | – | – | ✓ | – | – | – |
| Shipments: create, ship, deliver (`commerce.shipments`) | ✓ | ✓ | – | ✓ | ✓ | – | – | – |
| Shipping settings (`commerce.shipping.settings`) | ✓ | ✓ | – | – | – | – | – | – |
| **CMS** | | | | | | | | |
| Pages, menus, banners, SEO, blog (`cms.*`) | ✓ | ✓ | ✓ | – | – | – | – | – |
| **Learning** | | | | | | | | |
| Courses, sections, lessons (`learning.courses`) | ✓ | ✓ | V (marketing fields ✓) | V | – | – | O | – |
| Manual enrollment and unenrollment (`learning.enrollments`) | ✓ | ✓ | – | ✓ | – | – | O | – |
| Learner progress reports (`learning.reports`) | ✓ | ✓ | – | V | – | – | O | – |
| Certificates (`learning.certificates`) | ✓ | ✓ | – | V | – | – | O | – |
| **Assessment** | | | | | | | | |
| Question bank (`assessment.questions`) | ✓ | ✓ | – | – | – | – | O | V (assigned quizzes) |
| Quizzes and exams (`assessment.quizzes`) | ✓ | ✓ | – | – | – | – | O | – |
| Grading queue (`assessment.attempts.grade`) | ✓ | ✓ | – | – | – | – | O | O (assigned) |
| Results and analytics (`assessment.results`) | ✓ | ✓ | – | V | – | – | O | O |
| Grant extra attempts (`assessment.grants`) | ✓ | ✓ | – | ✓ | – | – | O | – |

### 4.3 End users (storefront and learner area)

| Capability | Guest | Customer / learner |
|---|---|---|
| Browse published products, courses and CMS pages | ✓ | ✓ |
| Preview free lessons (LRN-10, R2) | ✓ | ✓ |
| Cart | ✓ (session cart) | ✓ |
| Checkout (D3: sign-in required) | – | ✓ |
| Own orders, own payments (ORD-03) | – | O |
| Own courses, lessons and progress (LRN-06) | – | O (enrolled only) |
| Start or submit an attempt (ASM-08) | – | O (enrolled, or holding a grant) |
| Own results and certificates | – | O |
| Profile, data export and deletion request (CUS-01, CUS-10) | – | O |

End-user abilities are `auth.GuestAbility` where guests are allowed (`authorization.md#guests`), and they check `user.TenantID` and `user.ContactID` against the record. Content access (lessons, attempts) asks `learning/contract.HasAccess` and Assessment's own grant check. It does not depend on roles.

## 5. MVP simplification (D7) and what arrives in R2

| Aspect | MVP | R2 | R3+ |
|---|---|---|---|
| Platform roles | One role, `operator` (full). Operator MFA required (COR-03, ADR-0007 C1). | `owner`, `operator`, `support`, `billing`, `read_only` (COR-12). Impersonation (COR-13). | — |
| Tenant staff | `owner` + `admin` only. Every member is a full admin (D7, Q10). Admins author courses and questions. | Staff invitations (ADM-02). Predefined roles (PLT-07). Staff MFA (ADM-09). Instructor workspace (LRN-11). Grading queue (ASM-10). | Custom roles (PLT-08). API keys with scopes (COR-21). CRM and Ticketing roles. |
| Abilities | **Written per action from the first feature.** `tenancy.Permit` allows any member. | The role map is filled in. No call sites change. | The role map moves to tables. |
| Audit | Platform audit for operator actions | Tenant audit log (ADM-03), with impersonation | — |

The one MVP rule that saves R2 rework is that **every back-office action calls a named ability from day one**, even though every MVP ability allows every member.

## 6. Test expectations

- Every back-office resource has:
  - an authorization test per permission row that applies (`client.ActingAs(...)`, `authorization.md#testing`);
  - the cross-tenant test `tenancytest.AssertIsolated` (ADR-0008 §9).
- Every module route group has an entitlement test: a tenant without the module gets `404` on every route.
- In R2, an impersonation test proves the read-only scope, the deny list, expiry, and the audit entries.
- Abilities are plain functions, so the permission matrix can also be unit-tested by calling `policies.X(...)(&user)` with users of each role (`authorization.md#testing`).
