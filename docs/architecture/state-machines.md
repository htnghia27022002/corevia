# State machines

- Status: draft (living document, owned by the tech-architect, with the business analyst)
- Date: 2026-12-03
- Based on: ADR-0004, ADR-0005, ADR-0007, ADR-0008 (accepted), ADR-0009 (accepted 2026-12-03, §9 only), `domain-model.md`. Framework: `workflows.md`, `queues.md`, `events.md`, `database.md`, `queries.md`, `scheduling.md`.
- Catalogue: COR-05, COR-08, COR-25, SIGN-02 to SIGN-12, SF-05, ORD-02, PAY-01, PAY-02, PAY-06, INV-03, SHP-01, SHP-05, LRN-05, LRN-06, LRN-07a, LRN-08, ASM-08, ASM-10.

Durations marked **(proposal)** need the product owner's confirmation. Q36 covers the tenant periods, and Q11 the refund rules.

## 0. Common rules for every machine

1. **One status column is the source of truth.** Each machine is a `status` string column checked against a Go enum in the model file. A history table records every transition (`from`, `to`, `actor`, `reason`, `occurred_at`).
2. **Transitions are compare-and-set.** A transition is a guarded update inside `db.Transaction` (`database.md#transactions`): `update ... set status = :to where id = :id and status = :from`. When zero rows change, the transition already happened (or another one won), and the caller treats it as a no-op. Where a transition also reads other rows (stock, attempt counts), it takes `LockForUpdate` on them first (`queries.md#pessimistic-locking`).
3. **Side effects follow the commit.** Events and jobs dispatched with the transaction's `ctx` wait for the commit and are discarded on rollback (`events.md#database-transactions`, `queues.md#jobs-and-database-transactions`). An event is dispatched only when the compare-and-set changed a row, so a replayed trigger never publishes twice. The listeners are still idempotent (`domain-model.md` §9).
4. **Timers** are delayed jobs dispatched with `queue.DelayUntil(...)` (`queues.md#connections-queues-and-delays`). Delays longer than SQS's 15-minute limit are held by Laravel (`queues.md#amazon-sqs`). Module queues must not be FIFO queues, because FIFO queues cannot delay jobs. Every timer has a **safety-net sweep**: a scheduled `OnOneRunner` task fans out one job per tenant that has the module (ADR-0004), and each job applies overdue transitions inside `tenancy.Run`. A sweep can never run across tenants, because each job is bound to one tenant's database (ADR-0008).
5. **Everything runs in a tenant context.** Jobs carry `TenantID` and use `tenancy.Job`, and workflow steps call `tenancy.Run`, which binds the tenant's own database (ADR-0008 §2.3). Record IDs repeat across tenant databases, so `StartOnce` keys, workflow tokens and timer keys include the tenant (ADR-0008 §4). The tenant lifecycle is the exception: it lives in central tables and runs in the control plane.

### 0.1 Durable workflow or simple state field?

`workflows.md` describes workflows for processes that "span days rather than seconds": they sleep, wait for callbacks, retry steps with backoff, and resume after deploys. It also sets the costs:
- `Handle` must replay deterministically;
- renaming a step or changing its type affects runs in flight, and rewriting the flow needs a new workflow type (`workflows.md#changing-a-workflow-with-runs-in-flight`);
- only one unfinished run may own a token (`workflows.md#waiting-and-resuming`).

The rule used here:
- **Use a workflow** when a process has several external side effects that must each happen once, with retries, and a bounded lifetime (minutes to weeks).
- **Use a state field** when transitions are driven by people or webhooks one at a time, when the "process" lives as long as the record (months or years), or when deadlines are edited by people. A workflow run pinned to a record for years would carry old code across every deploy, and an edited deadline would mean cancelling and restarting runs.

| Machine | Implementation | Why |
|---|---|---|
| Tenant lifecycle | **State field** plus deadline columns, a daily sweep, and Core actions | Lives as long as the tenant. Deadlines (trial end, grace, retention) are edited by operators. |
| Self-service signup (SS) | **Workflow** `SignUpTenant` (`StartOnce` keyed by the pending tenant), which ends in `ProvisionTenant`. The status of the pending row is still the source of truth. | Bounded (days). Waits for the verification, approval and payment tokens with `run.WaitWithin`, and cleans up on timeout (ADR-0007 §5.1). |
| Tenant dunning (R2) | **Workflow** `TenantDunning` (`StartOnce` key `tenants.<id>.dunning`) | Bounded (the grace period). Sends reminders, waits for an `InvoicePaid` token with `run.WaitWithin`, and ends in suspension or recovery. |
| Tenant provisioning | **Action** `ProvisionTenant` (one central transaction), then **workflow** `ProvisionTenantDatabase` (`StartOnce` key `tenants.<id>.provision`). `core_tenants.status` stays the source of truth; `provisioning_step` records the sub-step. | Several external side effects (role, database, migrations, seeding), each once, with retries and a cleanup on failure (ADR-0008 §6.1) |
| Tenant purge (R2) | **Workflow** `PurgeTenant` (`StartOnce` key `tenants.<id>.purge`, `PurgeWhenFinished`) | Several steps (revoke the database role, files, video assets, search entries, cache keys, `DROP DATABASE`), each retried and resumable after a crash (`workflows.md#deleting-a-runs-data`, ADR-0008 §6.3) |
| Order and order line | **State fields** | Each transition is one transaction triggered by checkout, a webhook, staff or a listener. The only timer is the unpaid expiry (a delayed job). |
| Payment | **State field.** Refunds through a provider (R2) are a **workflow step** with an idempotency key. | Webhooks drive the capture. A refund call must not be repeated, and `workflow.CurrentStep(ctx).Key` gives a stable idempotency key (`workflows.md#retries-and-timeouts`). |
| Stock reservation | **State field** plus an expiry job | Short-lived, one transaction per transition |
| Shipment | **State field** (MVP: staff actions). Carrier booking (R2) is a **workflow** `BookShipment` | MVP transitions are manual. Carrier booking calls an external API with retries, then waits for tracking webhooks. |
| Enrollment | **State field** | Lives for years. Grants and revocations are single transactions. |
| Tenant queue breaker (amended by ADR-0009, accepted 2026-12-03) | **State field** in `core_tenant_queue_states`, mirrored in the cache | Changes in seconds, driven by failure counters and operators (§9.1) |
| Tenant lane move (amended by ADR-0009, accepted 2026-12-03) | **State field** in `core_tenant_lanes` | One switch transaction, then natural draining (§9.2) |
| Tenant storage move (amended by ADR-0009, accepted 2026-12-03) | **Workflow** `MoveTenantStorage` (`StartOnce` key `tenants.<id>.storage-move`); `core_tenant_infra.storage_move_state` is the source of truth | Many copy steps, each retried and resumable (§9.3) |
| Assessment attempt | **State field** plus a deadline job | Short-lived, but the timer must be authoritative on the server whatever the job does. The submit guard enforces the deadline. |

## 1. Tenant lifecycle (Core, platform-level, COR-05, COR-08, COR-25, SIGN-02 to SIGN-12)

The enum has ten states from the MVP (ADR-0007 §5.2). A self-service signup enters the registry as a `core_tenants` row in `pending_verification` **before** anything is provisioned (SIGN-02). `ProvisionTenant` is the only way into `provisioning`.

```
 SELF-SERVICE (SS)                                              OPERATOR CONSOLE (MVP)
 RegisterSignup                                                 ProvisionTenant(new request)
      │                                                                   │
      ▼                                                                   │
 ┌──────────────────────┐ verified, switch on ┌──────────────────┐        │
 │ pending_verification ├────────────────────►│ pending_approval │        │
 └──┬─────────┬─────────┘                     └──┬─────────┬─────┘        │
    │ expired │ verified, switch off             │approved │ rejected /   │
    ▼         │                                  │         │ expired      │
 (deleted)    ▼                                  ▼         ▼              │
       payment needed? ──yes──► ┌─────────────────┐   (deleted)           │
       (paid plan, no trial,    │ pending_payment ├──abandoned──►(deleted)│
        or card-first trial)    └────────┬────────┘                       │
              │ no                       │ InvoicePaid /                  │
              │                          │ SubscriptionActivated          │
              ▼                          ▼                                ▼
       ═════════════════ ProvisionTenant (single entry point, idempotent) ══════════
                                         │
                                         ▼
                                  ┌───────────────────────────────────────────────┐
                                  │ provisioning                                  │
                                  │  creating_database → migrating → seeding      │
                                  │  (failed: database dropped, operator retries) │
                                  └──┬────────┬───────────────────────────────────┘
                       trial plan    │        │ no trial / paid / manual billing
                                     ▼        ▼
     ┌───────┐ converted ┌────────┐ PaymentFailed ┌──────────┐
     │ trial ├──────────►│ active ├──────────────►│ past_due │
     └───┬───┘           └─┬──▲───┘◄──────────────┴────┬─────┘
         │ trial ended +   │  │      InvoicePaid       │ grace ended
         │ trial grace     │  │ reactivate             ▼
         │                 │  │                  ┌───────────┐
         └─────────────────┼──┼─────────────────►│ suspended │
                operator   └──┼─────────────────►└─────┬─────┘
                (abuse, legal)│ reactivate             │ suspended too long /
                              │                        │ cancel
                              │                        ▼
   any of trial, active,      │                  ┌───────────┐ retention ended ┌────────┐
   past_due, suspended ───────┼─────cancel──────►│ cancelled ├────────────────►│ purged │
                              └──────reactivate──┴───────────┘  PurgeTenant    └────────┘
                                 (within retention)
```

**Gate order for SS:** verification, then approval (when the switch is on), then payment (when needed), then `ProvisionTenant`. Approval comes before payment so that nobody is charged and then rejected. Pending rows hold no tenant data, so expired, rejected or abandoned signups are **deleted**: the slug is released, and `core_signups` and the platform audit keep the record.

### 1.1 What each state means for each surface

| State | Storefront | Back office | API, jobs, schedules | Billing |
|---|---|---|---|---|
| `pending_verification`, `pending_approval`, `pending_payment` | Neutral "not found" page (`404`, COR-02): nothing is reachable | No back office yet. The signup status page is on `www.` (`signup.show`). | None | Nothing charged before `pending_payment`, then awaiting the first payment |
| `provisioning` | Neutral "temporarily unavailable" page (`503`, COR-02 BR-4; was "coming soon") | Owner invitation pending | The `ProvisionTenantDatabase` workflow and module seeding jobs only | — |
| `trial` | Open | Open, with a trial banner | Open | No charge |
| `active` | Open | Open | Open | Charged |
| `past_due` | Open | Open, with a payment banner for owner and admins | Open | Dunning |
| `suspended` | Neutral "temporarily unavailable" page (`503`, no tenant details) | **Read-only**: non-GET requests refused, except billing pages for the owner | Scheduled per-tenant work skipped. Inbound payment webhooks still accepted. | No new charges |
| `cancelled` | Neutral "temporarily unavailable" page (`503`, COR-02 Q-1: the tenant may still be reactivated) | Owner only: data export (COR-15) and reactivation request | Skipped, except export and purge | Stopped |
| `purged` | Neutral "not found" page (`404`). The subdomain stays **held** by the tombstone for the hold period, then is released (T15a; COR-02 Q-8(b), ADR-0011 §5) | `404` | None | — |

A tenant whose database is missing, unreachable or behind the required schema also gets the neutral "temporarily unavailable" page on its storefront (COR-02 BR-4).

The storefront host gate (`tenancy.ResolveHost`, COR-02) reads the status through a host cache of at most 30 s. `tenancy.Scope` (back office) reads it on every request. So a suspension takes effect within 60 s without any module code (ADR-0007 §1, COR-02 BR-11).

### 1.2 Transitions

| # | From → To | Trigger | Guard | Side effects | Event |
|---|---|---|---|---|---|
| T1 | — → `pending_verification` | `RegisterSignup` (SIGN-02) | Slug valid, free and not reserved (COR-02). IP and email rate limits. CAPTCHA (SIGN-11). Plan is public. An email that is already pending resends the verification instead. | Registry row with no entitlements, domains or memberships. The slug is held for 7 days **(proposal)**. Unverified `staff` user. `core_signups` row. Verification mail. Start `SignUpTenant`. | — |
| T1x | `pending_*` → (deleted) | `SignUpTenant` timeout (unverified after 7 days, unpaid after 7 days **(proposals)**), or an operator rejects it (SIGN-12) | Still in the same `pending_*` state (CAS) | Delete the registry row and release the slug. Record the outcome on `core_signups` and in the platform audit. A neutral email on rejection. | — |
| T2a | `pending_verification` → `pending_approval` | Email verified (SIGN-03) | `signup_requires_approval` is on | Added to the approval queue with risk signals | — |
| T2b | `pending_approval` → next gate | An operator approves (SIGN-12) | Operator permitted (`roles-and-permissions.md` §3) | Continue to T2c or T3 | — |
| T2c | `pending_verification` / `pending_approval` → `pending_payment` | Verified (and approved, when required) | Paid plan without trial, or a trial that requires a card (Q39) | `billing.StartSubscription`. Checkout (SIGN-06). | — |
| T3 | `pending_*` → `provisioning`, or — → `provisioning` (console) | `ProvisionTenant(ctx, req)`. From SS: after the last gate (`InvoicePaid`, `SubscriptionActivated`, or no payment needed). From the console: directly. | Idempotency key: when it is already used, return the existing tenant. Slug not reserved. Every required gate passed. | One central transaction: tenant row (or update of the pending row) with `provisioning_step = creating_database`, primary domain, entitlements from the plan, owner membership (SS) or invitation (console), `core_tenant_databases` row (`creating`). Starts `ProvisionTenantDatabase` on commit. | — |
| T3a | `provisioning` sub-steps: `creating_database` → `migrating` → `seeding` → (cleared) | `ProvisionTenantDatabase` steps: create the role and the database, run the tenant migrations, seed Core defaults in the tenant database (ADR-0008 §6.1) | Each step is idempotent (checks `pg_roles`, `pg_database`, applied migrations) | When seeding is done: `core_tenant_databases.status = ready`, `provisioning_step` cleared | `core.TenantProvisioned` |
| T3b | `provisioning` sub-step → `failed` | A step fails permanently | `core_tenant_databases.status` is still `creating` | Cleanup drops the new database and role, records the error. The operator retries, which starts a new run (T3a again). | — |
| T4 | `provisioning` → `trial` | The tenant database is `ready` (T3a), and all entitled modules report `ready_at`, or a timeout of 10 minutes (proposal) after `TenantProvisioned`, after which the tenant opens and unready modules show "setting up" | The plan has `trial_days > 0` | `trial_ends_at = now + trial_days` | `core.TenantStatusChanged` |
| T5 | `provisioning` → `active` | Same as T4 | No trial, or manual billing (the MVP default) | — | `core.TenantStatusChanged` |
| T6 | `trial` → `active` | `SubscriptionActivated` or `InvoicePaid` (billing contract), or an operator action (manual billing) | — | Clear `trial_ends_at` | `core.TenantStatusChanged` |
| T7 | `trial` → `suspended` (reason `trial_ended`) | Daily sweep | `now > trial_ends_at + 3 days` **(proposal: 3-day trial grace)**. Reminders at −7, −1 and 0 days. | — | `core.TenantStatusChanged` |
| T8 | `active` → `past_due` | `PaymentFailed` (billing contract), or an operator action | Not the house tenant | `grace_ends_at = now + 14 days` **(proposal)**. Start the `TenantDunning` workflow (R2). | `core.TenantStatusChanged` |
| T9 | `past_due` → `active` | `InvoicePaid` | — | Resume the dunning run with the paid token. The run ends. | `core.TenantStatusChanged` |
| T10 | `past_due` → `suspended` (reason `non_payment`) | The dunning workflow at `grace_ends_at` (the daily sweep is the safety net) | Still `past_due`. Not the house tenant. | — | `core.TenantStatusChanged` |
| T11 | `active` / `trial` / `past_due` → `suspended` | Operator (reason `abuse`, `legal`, `tenant_request`) | Reason required. Re-auth for `legal`. | Notify the owner | `core.TenantStatusChanged` |
| T12 | `suspended` → `active` | Operator, or `InvoicePaid` when the reason is `non_payment` or `trial_ended` | The reason allows automatic reactivation | — | `core.TenantStatusChanged` |
| T13 | `trial` / `active` / `past_due` / `suspended` → `cancelled` | Owner request, operator, or the daily sweep after 60 days in `suspended` for `non_payment` **(proposal)** | Not the house tenant (unless the operator does it by hand) | `purge_after = now + 30 days` **(proposal, Q36)**. `billing.Cancel`. Export offered to the owner. | `core.TenantStatusChanged` |
| T14 | `cancelled` → `active` | Operator reactivation | `now < purge_after` | Clear `purge_after`. `billing.StartSubscription`. | `core.TenantStatusChanged` |
| T15 | `cancelled` → `purged` | Daily sweep starts `PurgeTenant` at `purge_after` | Still `cancelled`. Not the house tenant. Re-auth when the operator triggers it early. | The workflow revokes the tenant database role's login, deletes files under `tenants/{id}/`, video assets, search entries and `t:{id}:` cache keys, then drops the tenant database and its role (`DROP DATABASE`, ADR-0008 §6.3). It releases the custom domains (COR-07), then keeps only a tombstone row (`id`, `slug`, dates) and a deletion record. **The tombstone keeps its slug**, so the subdomain stays taken and answers the neutral `404` until T15a (COR-02 Q-8(b)). | `core.TenantPurged` |
| T15a | `purged` (slug held) → `purged` (slug released) | Daily sweep at `purged_at + hold` **(proposal: 35 days, the same as the backup expiry, SM-1)** | Still `purged`. Compare-and-set on the slug. | Replace the slug with `~<tenant id>`, a value outside the subdomain format, so the name becomes available and can never resolve. Keep a hash of the old slug in the deletion record. (COR-16; ADR-0011 §5) | — |

**Retention after purge (proposal, Q36):** PITR backups of the tenant's cluster and the per-tenant dumps expire **35 days** after the purge (ADR-0006 §9, ADR-0008 §6.4), so the tenant's data is gone from every store within 35 days of `purged`. The deletion record states this date.

**Idempotency:**
- `ProvisionTenant` uses its idempotency key (`signup:<tenant_id>` for SS, a form key for the console), so a retried payment webhook never provisions twice. `ProvisionTenantDatabase` is started with `StartOnce`, and each of its steps checks what already exists. Billing webhooks are also de-duplicated by `core_billing_events`.
- Every other transition is a compare-and-set on `core_tenants.status`.
- Billing events are de-duplicated by `core_billing_events (provider, provider_event_id)`.
- The workflows use `StartOnce`, so a second `PaymentFailed` while dunning returns the existing run (`workflows.md#starting-a-run-once`).

**House tenant (ADR-0007):** T7, T8, T10, T13 (automatic) and T15 are never applied automatically to the house tenant.

## 2. Order and order lines (Commerce, SF-05, ORD-02)

### 2.1 Order

```
            checkout (reserve stock, create payment intent)
                              │
                              ▼
                    ┌──────────────────┐  payment expired / failed (final)
                    │ pending_payment  ├──────────────────────────┐
                    └────────┬─────────┘  staff cancel             │
                             │ payment captured                    ▼
                             ▼                              ┌───────────┐
                         ┌──────┐                           │ cancelled │
                         │ paid │──staff cancel (R2: with ──►└───────────┘
                         └──┬───┘   refund + revoke)              ▲
             some lines     │  all lines fulfilled                │
             fulfilled      ▼                                     │
               ┌─────────────────────┐   rest fulfilled   ┌───────┴───┐
               │ partially_fulfilled ├───────────────────►│ fulfilled │
               └─────────────────────┘                    └─────┬─────┘
                                                                │ N days after the last
                                                                ▼ delivery (R2, PLT-11)
                                                          ┌───────────┐
                                                          │ completed │
                                                          └───────────┘
```

**The order status is derived from the line statuses** (ORD-02). After every line transition, in the same transaction:

| Lines (ignoring `cancelled` lines) | Order status |
|---|---|
| Any line `awaiting_payment` | `pending_payment` |
| All lines in a paid state, none fulfilled | `paid` |
| Some lines fulfilled, some not | `partially_fulfilled` |
| All lines fulfilled (`delivered` for physical, `fulfilled` for the others) | `fulfilled` |
| All lines `cancelled` | `cancelled` |

`payment_status` is a separate field: `unpaid`, `paid`, `partially_refunded`, `refunded` (§3).

### 2.2 Order line, by product type

```
 physical:  awaiting_payment ─► to_ship ─► shipped ─► delivered        (R2: ─► returned)
                    │              │          (shipment §5 drives these)
                    └─► cancelled ◄┘ (staff, before shipping; stock released or returned)

 course:    awaiting_payment ─► awaiting_fulfilment ─► fulfilled ─► revoked (refund, R2)
 test (R2):          same as course (attempt grant instead of enrollment)
 digital (R2): awaiting_payment ─► fulfilled (download link issued)
```

### 2.3 Transitions

| # | Transition | Trigger | Guard | Side effects | Events | Idempotency |
|---|---|---|---|---|---|---|
| O1 | — → order `pending_payment`, lines `awaiting_payment` | Checkout (SF-05) | Signed in (D3). Prices recomputed from current products. Every type allowed by entitlements. Stock available for physical lines (§4). Course not already owned (`learning/contract.HasAccess`). | One transaction: order, lines (price snapshot), reservations (§4 R1), payment intent row (§3), `expires_at = now + 30 min` **(proposal, PLT-11 later)**. Delayed job `ExpireUnpaidOrder` at `expires_at`. | `commerce.OrderPlaced` | `unique (checkout_key)`. The checkout form carries a key generated when the page renders, so a double submit returns the same order. |
| O2 | `pending_payment` → `paid`. Lines: physical → `to_ship`, course/test → `awaiting_fulfilment` | Payment captured (§3 P3), in the same transaction as the payment transition | The order is still `pending_payment` (CAS). For a late capture after O3, see §3 P7. | Commit reservations (§4 R2). Create the shipment row for physical lines (§5). | `commerce.OrderPaid` | CAS on the order status. `OrderPaid` is dispatched only when the CAS changed the row. |
| O3 | `pending_payment` → `cancelled` (reason `payment_timeout`) | `ExpireUnpaidOrder` job, or the sweep | Still `pending_payment`. Payment not `captured`. | Release reservations (§4 R3). Mark the payment `expired`. | `commerce.OrderCancelled` | CAS. A job that runs twice is a no-op. |
| O4 | `pending_payment` → `cancelled` (reason `payment_failed`) | The payment fails for good (§3 P4) | — | As O3 | `commerce.OrderCancelled` | CAS |
| O5 | course/test line `awaiting_fulfilment` → `fulfilled` | `learning.EnrollmentCreated` / `assessment.AttemptsGranted` with `Source = order_line:<id>` | Line still `awaiting_fulfilment` | Store `fulfilled_ref`. Recompute the order status. | — | CAS on the line |
| O6 | physical line `to_ship` → `shipped` → `delivered` | Shipment transitions (§5) | Matching shipment | Recompute the order status | `commerce.ShipmentDelivered` | CAS on the line |
| O7 | `paid` / `partially_fulfilled` → `cancelled` (staff) | Staff (ORD-02) | **MVP:** allowed only before any physical line is shipped. **Refunds are not in the MVP** (PAY-06 is R2), so the staff member records an offline refund reference. | Physical lines: stock returned (movement `return`). Course lines: `learning/contract.RevokeSource`. | `commerce.OrderCancelled` | CAS. Revocation is idempotent per source. |
| O8 | course line `fulfilled` → `revoked` (R2) | Full refund of the line (§3 P6) | Q11 policy (for example, not after X % progress) | `RevokeSource(order_line:<id>)` | `commerce.OrderLineRefunded` | CAS |
| O9 | `fulfilled` → `completed` (R2) | Delayed job N days after the last delivery (PLT-11) | No open return request | — | — | CAS |

**Mixed order example (the MVP staging run (a)).** One physical line and one course line:
1. O1: the order is placed. The physical line's stock is reserved.
2. P3 and O2: the payment is captured. The order is `paid`, the physical line is `to_ship` and its reservation committed, and the course line is `awaiting_fulfilment`.
3. The Learning listener grants an enrollment, and O5 sets the course line to `fulfilled`. The order is `partially_fulfilled`.
4. Staff ship and then deliver (O6). The order is `fulfilled`.

## 3. Payment (Commerce, PAY-01, PAY-02, PAY-06)

```
 ┌─────────┐ provider confirms auth ┌────────────┐ capture ┌──────────┐ partial refund ┌────────────────────┐
 │ pending ├───────────────────────►│ authorised ├────────►│ captured ├───────────────►│ partially_refunded │
 └─┬──┬────┘  (card gateways only)  └─────┬──────┘         └────┬─────┘                └─────────┬──────────┘
   │  │  direct capture (QR, wallet)      │ void / auth expiry  │ full refund                    │ rest refunded
   │  └───────────────────────────────────┼────────────────────►│                                ▼
   │ declined / error                     ▼                     └──────────────────────────►┌──────────┐
   ▼                                 ┌─────────┐                                            │ refunded │
 ┌────────┐   no answer by expiry    │ voided  │                                            └──────────┘
 │ failed │   ┌─────────┐            └─────────┘
 └────────┘   │ expired │◄── pending past expires_at
              └─────────┘
```

| # | Transition | Trigger | Guard | Side effects | Events | Idempotency |
|---|---|---|---|---|---|---|
| P1 | — → `pending` | Checkout (O1) | Tenant's provider enabled (PLT-09) | Provider session created **after the commit**, in a job (keeps the HTTP call out of the transaction). Session lifetime **15 minutes**, shorter than the 30-minute order expiry, to reduce late captures. | — | `idempotency_key` (unique) sent to the provider |
| P2 | `pending` → `authorised` | Verified webhook or return-URL check | Amount and currency equal the payment | — | — | Event de-duplication (below) |
| P3 | `pending` / `authorised` → `captured` | Verified webhook (`capture` / `paid`) | Amount and currency match. Otherwise the payment is flagged `needs_review` and nothing is captured. | O2 in the **same transaction** | `commerce.OrderPaid` (from O2) | De-duplication plus CAS |
| P4 | `pending` → `failed` | Webhook (declined) or provider error | Final failure, as the provider reports it | O4 when no other payment on the order can still succeed (the MVP has one payment per order) | `commerce.PaymentFailed` | De-duplication plus CAS |
| P5 | `pending` → `expired` | O3 | — | — | — | CAS |
| P6 | `captured` → `partially_refunded` / `refunded` (R2) | Staff refund (PAY-06) | `refunded_total + amount <= captured amount` (row lock on the payment) | `commerce_refunds` row. **Workflow** `RefundPayment` calls the provider with `workflow.CurrentStep(ctx).Key` as the idempotency key (`workflows.md#retries-and-timeouts`), and fails fast on permanent errors with `workflow.Fatal`. | `commerce.OrderLineRefunded` for fully refunded lines | Refund `idempotency_key`. Provider idempotency key. |
| P7 | Late capture: webhook `captured` for an order already `cancelled` (O3) | Webhook | — | Try to re-reserve the physical stock. If every line can be served, reopen the order to `paid` (O2, with a history entry `late_payment`). Otherwise mark the order `needs_attention` for staff, who refund (offline in the MVP). Course lines are always servable. | `commerce.OrderPaid` when reopened | CAS on `cancelled` with reason `payment_timeout` only |

**Webhook handling (PAY-02):**
1. The route is a `Bare` route on `api.<platform-domain>/webhooks/payments/{provider}/{tenant}`. The tenant is in the path because each tenant has its own merchant account (D20).
2. The handler resolves the tenant (unknown tenant: `404`) and enters `tenancy.Run`, which binds that tenant's database.
3. It verifies the signature with **that tenant's** credentials. An invalid signature gets `401`, and the event is logged with `signature_valid = false`.
4. It inserts `commerce_payment_events` with `InsertOrIgnore` on `unique (provider, provider_event_id)` (`queries.md`). Zero rows inserted means a duplicate: answer `200`, and do nothing.
5. It applies the transition (P2–P4, P7) by CAS, in the same transaction.
6. It answers `2xx` only after the commit (the `tenancy.Scope` rollback rule, ADR-0004 V1). The provider retries on any other answer.
7. Return-URL checks (the browser coming back) never change state on their own. They only call the provider's status API, which goes through the same CAS path.

## 4. Stock reservation (Commerce, Warehouse sub-entitlement, INV-03)

```
          checkout (O1)
               │
               ▼
          ┌────────┐  payment captured (O2)   ┌───────────┐
          │ active ├─────────────────────────►│ committed │
          └─┬────┬─┘                          └───────────┘
  order     │    │ expires_at passed
  cancelled │    │ (ExpireUnpaidOrder / sweep)
  or failed ▼    ▼
   ┌──────────┐ ┌─────────┐
   │ released │ │ expired │
   └──────────┘ └─────────┘
```

Stock level counters (`commerce_stock_levels`): `available = on_hand - reserved`. Check constraints `reserved >= 0` and `on_hand >= reserved` stop a bug from overselling.

| # | Transition | Trigger | Guard | Effect on counters | Movement | Idempotency |
|---|---|---|---|---|---|---|
| R1 | — → `active` | O1 | `LockForUpdate` on the stock-level row (`queries.md#pessimistic-locking`). `available >= quantity`. No backorders (Q15). | `reserved += q` | `reservation` (+q reserved) | `unique (order_line_id)` |
| R2 | `active` → `committed` | O2 | CAS `status = 'active'` | `reserved -= q`, `on_hand -= q` | `sale` | CAS |
| R3 | `active` → `released` | O3 (timeout reason recorded as `expired`), O4, O7 | CAS | `reserved -= q` | `release` | CAS |
| R4 | `committed` → (stock returned) | O7 after commit, or a return (R2) | Line not shipped (O7) or return received (ORD-09) | `on_hand += q` | `return` | Unique movement reference per line and reason |

- **Expiry timer:** `expires_at` equals the order's `expires_at`, and `ExpireUnpaidOrder` (O3) releases the reservations. The safety net is a sweep **every 5 minutes** (proposal) that fans out one job per tenant with Commerce (ADR-0004). At the expected scale (Q20: under 20 tenants) this is cheap. With many more tenants, revisit with a platform-level due-timer index.
- **Lock order:** the checkout locks stock rows in ascending `product_id` order, to avoid deadlocks between two carts.
- Course and test lines never reserve stock.

## 5. Shipment (Commerce, Shipping sub-entitlement)

```
 MVP (manual, flat fee):   pending ──► shipped ──► delivered
                              │           │
                              └─► cancelled (order cancelled before shipping)

 R2 (carrier, SHP-04/05):  pending ─► booked ─► picked_up ─► in_transit ─► delivered
                                                     │             │
                                                     └─► failed_attempt ─► returned_to_sender (R3+)
```

| # | Transition | Trigger | Guard | Side effects | Events | Idempotency |
|---|---|---|---|---|---|---|
| S1 | — → `pending` | O2, for orders with physical lines | One shipment per order in the MVP | — | — | `unique (order_id)` in the MVP |
| S2 | `pending` → `shipped` | Staff enter the carrier and tracking number | Order `paid` or `partially_fulfilled` | Lines `to_ship` → `shipped` (O6) | — | CAS |
| S3 | `shipped` → `delivered` | Staff (MVP), carrier webhook (R2) | — | Lines → `delivered`. Recompute the order. | `commerce.ShipmentDelivered` | CAS. Carrier events de-duplicated like payment events. |
| S4 | `pending` → `cancelled` | O7 | Not shipped | — | — | CAS |
| S5 | `pending` → `booked` (R2) | Workflow `BookShipment`: carrier API call with an idempotency key, label stored, then waits for tracking webhooks through an inbox token (`workflows.md#inboxes`). Each carrier status becomes a CAS transition. | Carrier configured (PLT-10) | Tracking number and label | — | `StartOnce` key `shipments.<id>.booking` |

## 6. Enrollment (Learning, LRN-05, LRN-06, LRN-07a, LRN-08)

```
      grant (any source)              all required lessons done
   ─────────────────────► ┌────────┐  + required quizzes passed  ┌───────────┐
                          │ active ├────────────────────────────►│ completed │
                          └─┬───┬──┘                             └─────┬─────┘
       last active source   │   │ expires_at passed (R2, LRN-08)       │ last active source
       revoked              │   ▼                                      │ revoked (Q11)
                            │ ┌─────────┐  extended / new grant        │
                            │ │ expired ├──────────────► active        │
                            │ └─────────┘                              │
                            ▼                                          │
                         ┌─────────┐◄──────────────────────────────────┘
                         │ revoked ├──── new grant (new source) ──► active
                         └─────────┘
```

| # | Transition | Trigger | Guard | Side effects | Events | Idempotency |
|---|---|---|---|---|---|---|
| E1 | — → `active` | `GrantEnrollment(contact, course, source)`, called by the `commerce.OrderPaid` listener (source `order_line:<id>`) or by staff (LRN-07a, source `manual:<uuid>`) | Course published. Learning entitled. | Upsert `learning_learners`. Insert the source. `expires_at` null (D6, lifetime). | `learning.EnrollmentCreated` (per source) | `unique (source_type, source_ref)` on sources. `unique (contact_id, course_id)` on enrollments. A second source on an existing enrollment adds only the source. |
| E2 | `active` → `completed` | `learning.LessonCompleted` or `assessment.AttemptGraded` recompute | Every required lesson complete, and every `requires_pass` quiz passed | `completed_at`. R2: certificate. | `learning.CourseCompleted` | CAS |
| E3 | `active` / `completed` → `revoked` | `RevokeSource` (refund, order cancel, staff unenroll with reason) | No other active source remains | Access ends at once. Progress is kept (shown again if re-granted). | `learning.EnrollmentRevoked` | The source's `revoked_at` is set once. CAS on the enrollment. |
| E4 | `active` → `expired` (R2) | Delayed job at `expires_at`, plus the sweep | `expires_at <= now` | Reminders before expiry (LRN-08) | `learning.EnrollmentExpired` | CAS |
| E5 | `revoked` / `expired` → `active` | A new grant (new source), or staff extending (R2) | — | Clears `revoked` or `expires_at` | `learning.EnrollmentCreated` | As E1 |

Access to lesson content is checked on every request through `HasAccess` (`active` or `completed`). Progress writes are upserts on `unique (enrollment_id, lesson_id)`, so a double click or a retried request is harmless.

## 7. Assessment attempt (Assessment, ASM-08, ASM-10)

```
   StartAttempt ┌─────────┐ learner submits (now ≤ deadline + grace) ┌───────────┐
  ─────────────►│ started ├─────────────────────────────────────────►│ submitted │
                └────┬────┘                                          └─────┬─────┘
                     │ deadline + grace passed                             │ grade
                     │ (ExpireAttempt job / sweep / late submit)            │
                     ▼                                                     │
                ┌─────────┐ answers frozen at the deadline,                │
                │ expired ├─────────────────── grade ────────────────────►┤
                └─────────┘                                                │
                          all questions objective ┌─────────────┐◄─────────┤
                                                  │ auto_graded │          │ any essay (R2)
                                                  └─────────────┘          ▼
                                                     ┌────────────────────────┐ grader releases ┌────────┐
                                                     │ pending_manual_grading ├────────────────►│ graded │
                                                     └────────────────────────┘                 └────────┘
```

`auto_graded` and `graded` are terminal. Both publish `assessment.AttemptGraded`. `expired` is an attempt the timer ended. It is graded exactly like a submitted one, on the answers saved before `deadline_at`.

| # | Transition | Trigger | Guard | Side effects | Events | Idempotency |
|---|---|---|---|---|---|---|
| A1 | — → `started` | `assessment/contract.StartAttempt` (from the Learning course player, or from a grant) | The caller checked access (enrollment or grant). No other `started` attempt for the same quiz, learner and context (partial unique index). Attempt limit not reached, counted under `LockForUpdate` on the grant or on the learner's attempts for the quiz. | `deadline_at = started_at + time_limit` (server clock, `date.Now`). Snapshot the questions and option order. Delayed job `ExpireAttempt` at `deadline_at + 30 s`. Grants: `attempts_used += 1`. | — | The partial unique index. A second start returns the existing `started` attempt (resume). |
| A2 | `started` (autosave) | Learner saves answers | `now <= deadline_at + 30 s` **(grace for network latency, proposal)** | Upsert answers (`queries.md#upserts`), `saved_at = now` | — | Upsert per question |
| A3 | `started` → `submitted` | Learner submits | `now <= deadline_at + 30 s`. Otherwise A4 is applied instead. | Answers locked | `assessment.AttemptSubmitted` | CAS |
| A4 | `started` → `expired` | `ExpireAttempt` job, the 1-minute sweep (proposal), or a late submit or save | `now > deadline_at + 30 s` | Answers with `saved_at > deadline_at + 30 s` are ignored | `assessment.AttemptSubmitted` | CAS |
| A5 | `submitted` / `expired` → `auto_graded` | Immediately after A3 or A4, in the same transaction | Every question is objective (D5) | Score, `score_bp`, `passed = score_bp >= pass_mark_bp` | `assessment.AttemptGraded` | CAS |
| A6 | `submitted` / `expired` → `pending_manual_grading` (R2) | Same as A5 | At least one essay question | Objective parts scored. Queued for graders (ASM-10). | — | CAS |
| A7 | `pending_manual_grading` → `graded` (R2) | A grader releases the result | Every manual question scored. Grader permitted (`roles-and-permissions.md`). | Final score recalculated | `assessment.AttemptGraded` | CAS |

**Server-side timer.**
- The deadline is enforced by the **guards** on A2 to A4, not by the job. The job and the sweep only close attempts that the learner abandoned.
- The browser's countdown is display only, computed from `deadline_at` sent by the server.
- Correct answers and explanations are returned only after A5 or A7, and only within the quiz's `show_answers` setting (ASM-08).
- `ExpireAttempt` jobs go on the `assessment` queue (ADR-0006), so an exam-day spike scales `worker-assessment` alone.

**Why not a workflow.** An attempt workflow (`run.WaitWithin(submitToken, timeLimit)`) would be correct and short-lived. But it adds a run, a token and several queued advances per attempt for what a guard plus one delayed job already does. Q20 expects up to 500 simultaneous exam takers per tenant. The lighter tool is enough. Manual grading (A6–A7) waits on people for days, but each step is a single transaction, so it stays a state field.

## 8. Open items

| # | Item | Owner |
|---|---|---|
| SM-1 | Confirm the periods: trial grace 3 days, dunning grace 14 days, suspended-to-cancelled 60 days, retention 30 days, backups 35 days after purge (Q36), and the subdomain hold after purge (T15a, COR-02 Q-8(b); proposal 35 days) | Product owner |
| SM-2 | Confirm the unpaid-order expiry (30 minutes) and the payment session lifetime (15 minutes) with the chosen gateway (Q3) | Product owner, PAY-02 design |
| SM-3 | **The MVP has no refund feature (PAY-06 is R2), but LRN-05 says "a refund revokes the access", and ORD-02 cancels paid orders.** Proposal: the MVP staff cancel (O7) records an offline refund reference and revokes access. Gateway refunds arrive in R2. | Product manager, business analyst |
| SM-4 | Q11: may a course be refunded or revoked after the learner has completed it or passed X % of it? Affects the guards on O8 and E3. | Product owner |
| SM-5 | The late-capture rule (P7) needs the business analyst's acceptance: reopen if the stock still exists, otherwise staff refund | Business analyst, PAY-02 |
| SM-6 | The attempt grace (30 s) and the policy for answers saved during the grace | Business analyst, ASM-08 |

## 9. Tenant queues and storage (Core, platform-level) — **amended by ADR-0009 (accepted 2026-12-03)**

These machines are added by ADR-0009 (accepted by the product owner on 2026-12-03; this section was first recorded as proposed the same day). Each ships with its catalogue item (COR-29, COR-33, COR-34). They live in central tables and run in the control plane and in the `tenancy.Job` middleware. They never drop work: a paused or delayed job stays queued, and a job whose retry window ends becomes a failed job that can be retried (D24).

### 9.1 Tenant queue breaker (`core_tenant_queue_states`, per tenant and scope)

`scope` is a module (`commerce`, `core-tenant`, …) or `database` (the tenant's database, all modules).

```
              failures ≥ threshold in window and ratio ≥ threshold,
              or 3 consecutive database_unavailable
 ┌────────┐ ─────────────────────────────────────────────► ┌──────┐
 │ closed │                                                │ open │◄──────────────┐
 └───┬────┘ ◄──── probe succeeds ────┐                     └──┬───┘               │
     │  ▲                            │                        │ cooldown elapsed  │ probe fails
     │  │                     ┌──────┴────┐ ◄─────────────────┘                   │ (cooldown × 2,
     │  │                     │ half_open ├───────────────────────────────────────┘  max 1 h)
     │  │                     └───────────┘
     │  │ operator resume (any state)
     ▼  │
 ┌────────┐   operator pause (from any state)
 │ paused │
 └────────┘
```

| # | From → To | Trigger | Guard | Side effects |
|---|---|---|---|---|
| QB1 | `closed` → `open` | Failure counters in the middleware | Thresholds from the tenant profile | `retry_at = now + cooldown`, `trip_count + 1`, cache key `t:{id}:breaker:{scope}` set, platform audit (system), `core.TenantQueueTripped` alerts operators |
| QB2 | `open` → `half_open` | First job after `retry_at` | — | One probe job at a time (lock `t:{id}:probe:{scope}`) |
| QB3 | `half_open` → `closed` | The probe job succeeds | — | Counters reset |
| QB4 | `half_open` → `open` | The probe job fails | — | Cooldown doubled, at most 1 hour |
| QB5 | any → `paused` | Operator | Permission (`roles-and-permissions.md` §3), reason | Audit. Never closes by itself. |
| QB6 | `open`, `half_open`, `paused` → `closed` | Operator resume | Permission | Audit |

- Every transition is a compare-and-set on (`state`, `version`) (§0 rule 2), then a cache write after the commit.
- While `open` or `paused`: non-critical jobs of that tenant and scope are released without taking a slot or a database connection, and new dispatches go to the `-low` queue. **Critical jobs (ADR-0009 §2.4, Q50) are never held by any state of this machine.**
- If the cache store is unavailable, the middleware treats every breaker as `closed` (fail open) and logs a warning.

### 9.2 Tenant lane move (`core_tenant_lanes`, per tenant and module)

```
 (no row = shared lane) ──switch──► moving ──old lane drained──► active (on the new lane)
         ▲                                                              │
         └──────────── switch back (delete row, or switch to shared) ───┘
```

| # | From → To | Trigger | Guard | Side effects |
|---|---|---|---|---|
| LM1 | shared or `active` → `moving` | Operator moves the tenant's module | Target lane `active`, heartbeat within 5 minutes, serves the module, has room | One central transaction: `lane_id` = target, `previous_lane_id` = old, profile `version + 1`, audit. Cache cleared after commit; new dispatches reach the new lane within 15 s. |
| LM2 | `moving` → `active` | A Core sweep every 5 minutes | Pending counter for the old lane is 0 and no dispatch went there for an hour | `drained_at` set, `previous_lane_id` cleared |

- Jobs already queued are never moved; the old lane's workers run them. Workflow runs keep the queue they started on.
- A lane is retired only when every queue of the lane reports zero jobs, including delayed ones, and no tenant is assigned.

### 9.3 Tenant storage move (`core_tenant_infra.storage_move_state`)

```
 stable ──start──► copying ──all objects copied──► verifying ──counts and sizes match──► switched
                                                        │ mismatch                          │ 7 days + operator
                                                        └──► copying (retry missing)        ▼ confirms (re-auth)
 stable ◄────────────────────────────── old prefix deleted ─────────────────────────── cleanup
```

| # | From → To | Trigger | Side effects |
|---|---|---|---|
| ST1 | `stable` → `copying` | Operator starts `MoveTenantStorage` | `storage_move_from_id` = old, `storage_location_id` = new, profile version bumped. Writes go to the new location, reads try the new one then the old one, deletes go to both. |
| ST2 | `copying` → `verifying` | Last copy page done | — |
| ST3 | `verifying` → `switched` or back to `copying` | Ledger compared with object metadata | Reads use only the new location |
| ST4 | `switched` → `cleanup` | 7 days elapsed and an operator confirms with re-authentication | — |
| ST5 | `cleanup` → `stable` | Old prefix deleted | `storage_move_from_id` cleared |

Each step is a `run.Do` and is safe to repeat. A purge during a move deletes the prefix in both locations.
