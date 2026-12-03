# ADR-0009: Per-tenant workers, queues and file storage, managed from the control plane

- Status: accepted. Accepted by the product owner on 2026-12-03. Q47 to Q51 and the "Further points" below stay open: accepting the ADR accepts its proposals as the design, and the product questions remain open for numbers and confirmation.
- Date: 2026-12-03
- Deciders: product owner (approval of the approach and of the open questions below), tech lead
- Request: product owner, 2026-12-03: "Add an approach for managing workers, queues and S3 storage for tenants from the central side. On central we can view them, and configure them per plan if needed. When something goes wrong for one tenant, it must not affect other tenants."
- Builds on: ADR-0004 (context propagation, per-tenant rate limits, §5), ADR-0005 (module queues, `RequireModule`), ADR-0006 (process roles, `worker-<module>`, queue backend, connection budget), ADR-0007 (control plane on `admin.`, `core_tenant_usage`, platform audit), ADR-0008 (central database plus one database per tenant, `TenantPools`, `tenancy.Run`, `tenancy.Job`, verification items B1 to B11).
- Amends (in effect since acceptance on 2026-12-03; first written as proposed amendments): ADR-0006 §1, §3 (worker roles and lanes, queue backend), ADR-0007 §1 (console capabilities), ADR-0008 §2.3, §4, §6.3 (dispatcher, failed-job index, storage locations). Each of those ADRs carries an "amended by ADR-0009 (accepted 2026-12-03)" note. Companion documents with the same marker: `domain-model.md` §3.5, `roles-and-permissions.md` §3, `state-machines.md` §9.
- Queue backend: where this ADR names Amazon SQS or Laravel Cloud managed queues as the production queue backend, that choice is superseded by ADR-0010 (NATS JetStream), decided by the product owner on 2026-12-03. The per-tenant design (lanes, dispatcher, `tenancy.Job`, failed-job index, console) is backend-neutral and stays in effect; ADR-0010 maps it onto JetStream.
- Catalogue: decision **D24** (still marked proposed in the catalogue until the product manager updates it, Action item 14). Items **COR-28** (tenant infrastructure profile and plan limits, MVP), **COR-29** (per-tenant queue fairness, limits and circuit breaker, MVP), **COR-30** (per-tenant storage on a prefix, with quota and metering, MVP), **COR-31** (failed jobs per tenant in the console, R2), **COR-32** (queue and worker monitoring, R2), **COR-33** (dedicated worker lane, including moves, R3), **COR-34** (dedicated bucket, including moves, R3), **COR-35** (client-owned bucket, Later). Open questions **Q47** to **Q51**. Also touches COR-03, COR-09, COR-14, COR-15, COR-16, COR-20, COR-23, COR-26 (see "Impact on F-001 and the catalogue").

**Ground rules from the product owner's request (D24), applied throughout:**
1. Work over a limit is **delayed, never dropped**.
2. Control-plane work on the `core` queues is **never throttled by a tenant** (§2.1).
3. **Critical work is never paused** by a breaker or held back by a fairness cap (§2.4, Q50).
4. Retrying failed jobs that touch orders, payments or enrollments must be idempotent (§2.7).
5. Console screens show **counts, states and timings, never job payloads, error texts or file contents** (D21, §4).

## Context

ADR-0008 gives every tenant its own database, so a tenant's **data** cannot leak or be starved by another tenant's queries on the same database. Everything else that runs tenant work is still shared:

- **Queues and workers.** ADR-0006 gives each module a queue pair (`<module>-high`, `<module>`) and a `worker-<module>` role. Inside one module queue, the jobs of every tenant are mixed. One tenant that dispatches 50,000 import jobs, or whose jobs crash or hang, can fill the queue and the worker slots of that module for everyone.
- **The tenant database behind the workers.** Worker concurrency times replicas can open more tenant connections than one tenant database (behind PgBouncer, ADR-0008 §7) should take.
- **Object storage.** Files are in shared buckets under `tenants/{id}/` (ADR-0006 §3, ADR-0008 §4). Nothing yet limits how much one tenant stores, how fast it writes, or whether code can reach another tenant's prefix.
- **The scheduler.** Per-tenant fan-out (ADR-0008 §2.3) runs in one loop. One failing tenant must not stop the loop.
- **Visibility.** The control plane (ADR-0007) shows platform queue depth and failed workflow runs, but nothing per tenant. Operators cannot see which tenant is the noisy one, and cannot act on one tenant only.

The product owner asks for three things: **see** each tenant's workers, queues and storage from the control plane, **configure** them per plan (with per-tenant exceptions), and **contain** failures so that one tenant's problem stays that tenant's problem.

### What the framework gives (installed docs, `go.laravel.com` v0.1.1)

| Capability | Where | Consequence for this design |
|---|---|---|
| Drivers `database`, `redis`, `sqs`, `cloud` (SQS-backed), `sync`, `discard`, and custom drivers through `queue.Driver` | `queues.md#drivers`, `queues.md#writing-a-driver` | No driver offers per-tenant fairness inside a queue. Fairness must be built in the application. |
| A worker takes `--queue=a,b,c` **in priority order** and drains higher-priority queues first, with `--concurrency`, `--max-jobs`, `--max-time` | `queues.md#worker-options`, `queues.md#worker-concurrency` | Queue lists are static per process. Queues cannot be created per tenant on the fly and still be served. Lower queues starve while higher ones are busy. |
| `queue.OnQueue(name)` overrides a job's default `JobOptions().Queue` at dispatch | `queues.md#connections-queues-and-delays` | The application can pick a lane per dispatch. |
| Job options `Tries`, `Backoff`, `Timeout` (default 60 s), `RetryFor`, `MaxErrors`. **Releases count toward `Tries`**, so jobs that release often should use `RetryFor` | `queues.md#job-options`, `queues.md#limiting-errors` | Tenant jobs, which tenant limits may release, use `RetryFor` plus `MaxErrors`. |
| Job middleware wraps `Handle`, may return `queue.Release(delay)`, `queue.Delete()`, `queue.Fail(err)`, and may wrap `ctx`. A job's `Timeout` covers middleware and `Handle` together. There is no global job middleware: each job lists its middleware | `queues.md#job-middleware`, `queues.md#assigning-middleware-to-jobs` | `tenancy.Job` (ADR-0008) is the single enforcement point at execution time. The job registry guard keeps it on every tenant job. |
| `rate.Attempt` in a job returns `*rate.TooManyAttemptsError`; returning it **releases** the job until the limit allows it, or fails it if that would pass `RetryFor` | `rate-limiting.md#outside-a-request` | Per-tenant job rate limits are documented behaviour. |
| Atomic locks (`cache.Lock`, `Acquire`, `Release`, `Refresh`) shared across processes on the `redis` and `database` stores; counters (`cache.IncrementOrAdd`, `cache.Increment`) | `cache.md#atomic-locks`, `cache.md#counters` | Per-tenant concurrency slots and approximate backlog counters. |
| `queue:pause` / `queue:continue` per `connection:queue`, shared through the cache | `queues.md#pausing-queues` | Pausing a whole lane (dedicated lanes). Not per tenant inside a shared queue. |
| `queue.From(ctx).Sizes(ctx, connection, queue)`: `Pending`, `Delayed`, `Reserved`; `ok` is false when a driver cannot count | `queues.md#counting-jobs` | Depth per queue, never per tenant. |
| Failed jobs go to `failed_jobs` on `DB_QUEUE_FAILED_CONNECTION` for every driver **except `cloud`**, whose failed jobs live in the Laravel Cloud dashboard (`queue.Failer`) | `queues.md#the-jobs-table`, `queues.md#failed-jobs`, `go doc go.laravel.com/queue Failer` | A per-tenant failed-jobs console needs a non-`cloud` backend, or loses retry and forget (B13). |
| `queue.From(ctx).Failed()` returns `*queue.FailedJobs` with `All`, `Find`, `Forget`, `Flush`; `queue.Retry(ctx, FailedJob)` re-dispatches. Rows: `id, job_id, connection, queue, payload, error, failed_at` | `go doc go.laravel.com/queue FailedJobs`, `queue.Retry` | Retry and forget one job by ID from the console. No filter by tenant: the application keeps its own index. |
| The job ID from `Dispatch` matches `queue.AttemptOf(ctx).ID()` and the failed-jobs commands; `AttemptOf(ctx).Queue()` and `Number()` | `queues.md#dispatching-jobs`, `queues.md#inside-a-job` | Middleware can tie a failure to its tenant by job ID, and know the module from the queue name. |
| `queue.JobProcessed` (with `Duration`, `Outcome`) and `queue.JobFailed` (fires after the job is recorded and its `Failed` method ran) | `queues.md#events` | Failed-job index and alerting. These events carry no tenant. |
| SQS: queues must exist before use; delays above 15 minutes are held by Laravel; FIFO queues give per-group serial order but **cannot delay jobs** | `queues.md#amazon-sqs`, `queues.md#fifo-queues` | Lanes are created by infrastructure-as-code. FIFO is not used for module queues (`state-machines.md` §0). |
| Laravel Cloud managed queues autoscale workers on depth, latency and throughput | `queues.md#running-workers-on-laravel-cloud`, `deployment.md#deploying-to-laravel-cloud` | Per-queue worker clusters on Cloud are still unverified (ADR-0006 D2, here B12). |
| Workflows run on queue workers; the queue chosen at start applies **for the run's whole life**; attributes (`workflow.Attribute("tenant", …)`); `workflow.Find`, `Workflows.Retry`, `workflow.Cancel`; `Store.List(ctx, Filter{Status, Attributes})`; step `Tries`, `Backoff`, `Timeout`, `workflow.RetryAfter` (counts toward tries); events `RunCompleted`, `RunFailed`, `RunCancelled` | `workflows.md#starting-runs`, `#attributes`, `#inspecting-and-cancelling-runs`, `#retries-and-timeouts`, `go doc go.laravel.com/workflow Filter`, `Store` | Per-tenant run caps at start, per-tenant failed-run view and retry. A lane move does not move runs already started. |
| Scheduler: `OnOneRunner`, `WithoutOverlapping(For)`, `s.Job(...)` pushes a queued job | `scheduling.md#running-on-one-runner`, `#preventing-overlap`, `#scheduling-queued-jobs` | Fan-out runs as a queued job, not inside `schedule:run`. |
| Storage: named disks (`config.S3Disk{Bucket, Region, Endpoint, PathStyle, URL, Credentials}`, `config.CloudDisk`), `storage.Use(name)`, `storage.From(ctx).Build(config.Disk)` for on-demand disks, `TemporaryURL`, `TemporaryUploadURL` (returns URL, method, headers only), `Metadata`, `WriteStream`/`ReadStream`, `CopyToDisk`, `DeleteDirectory`, `config.ReadThroughDisk`. **Paths that start with `/` or contain `..` fail with `fs.ErrInvalid`.** `S3Disk` has no root-prefix option | `filesystem.md`, `go doc go.laravel.com/config S3Disk`, `go doc go.laravel.com/storage` | Tenant prefixes are applied by a Core service. Path escape is refused by the framework too. Direct uploads cannot be size-bounded by the signature (B17). |
| **Contradiction:** `filesystem.md#on-demand-disks` says a built S3 disk "generates both public and temporary URLs as usual"; `go doc storage Disk.Build` says "Built disks do not support Disk.URL or Disk.TemporaryURL" | both | Storage locations are **configured named disks**, not runtime-built ones, until B16 is resolved. |
| Services hold shared state behind a mutex | `services.md#shared-state-and-concurrency` | Profile memo and metric buffers live in Core services. |

## Decision

### Overview

```
                                  CONTROL PLANE (admin.<domain>, central DB only)
          plans ─► core_plan_infra ─┐
                                    ├─► effective tenant profile (cached, versioned)
 tenant overrides ─► core_tenant_infra ┘      │                  ▲ metrics (aggregates), failed-job index,
 lanes ─► core_queue_lanes, core_tenant_lanes │                  │ breaker states, storage usage
 buckets ─► core_storage_locations            │                  │
                                              ▼                  │
  request / job / scheduler ──► Core dispatcher (tenancy.Dispatch, StartWorkflow)
                                 admission: breaker, backlog caps, lane choice
                                              │ queue.OnQueue(<module>[-high|-low][-<lane>])
                                              ▼
        ┌──────── queue backend (SQS standard queues; Cloud managed queues in Phase 1, B12/B13) ───────┐
        │ (backend superseded by ADR-0010, NATS JetStream, 2026-12-03)                                   │
        │ shared lane: commerce-high · commerce · commerce-low │ dedicated lane t42: commerce-t42 · …    │
        └───────────────┬───────────────────────────────────────┴───────────────┬──────────────────────┘
                        ▼                                                       ▼
            worker-commerce (shared)                                 worker-lane-t42 (dedicated)
            each job: tenancy.Job middleware ─► status/entitlement ─► breaker ─► rate limit ─►
                      concurrency slot ─► tenant timeout ─► tenancy.Run (TenantPools) ─► Handle
                        │                                               │
                        ▼                                               ▼
                  tenant DB t_<id> (per-tenant role, ADR-0008)    Core files service ─► storage location
                                                                   (shared bucket prefix tenants/{id}/,
                                                                    or a dedicated bucket)
```

Four rules carry the design:
1. **One profile per tenant**, resolved from plan defaults and audited overrides, read from cache by every process.
2. **One way in for tenant background work**: the Core dispatcher at dispatch time and the `tenancy.Job` middleware at execution time. Both apply the profile.
3. **One way in for tenant files**: the Core files service, which resolves the tenant's storage location and prefix from the profile.
4. **Per-tenant caps everywhere, dedicated capacity only where paid for.** Fairness on shared lanes comes from caps, spill-over and circuit breakers, not from the queue backend.

### 1. Per-tenant infrastructure profile (central)

#### 1.1 Tables

All tables below are **central** (P in `domain-model.md`), on the central allow-list with the reason "control-plane configuration and aggregates, read before or outside a tenant context". None holds tenant business data.

**`core_plan_infra`** — plan defaults, one row per plan. Typed columns, not JSON, so the console validates them and migrations stay expand/contract. Business quotas (staff seats, products, emails) stay in `core_plans.limits` (COR-09). This table holds only infrastructure limits.

| Column | Type | Meaning |
|---|---|---|
| `plan_id` | FK `core_plans`, unique | |
| `job_concurrency_per_module` | int | Global cap on jobs of one tenant running at once in one module, across all replicas |
| `job_concurrency_total` | int | Cap across all modules (bounds load on the tenant database, §2.6) |
| `jobs_per_minute_per_module` | int | Execution rate limit |
| `backlog_soft_per_module` | int | Pending jobs on the main queue above which new jobs spill to `-low` (§2.3) |
| `backlog_hard_per_module` | int | Pending jobs above which **bulk** dispatches are delayed (§2.3) |
| `max_job_timeout_seconds` | int | Upper bound applied by the middleware (§2.4) |
| `max_retry_for_seconds`, `max_errors` | int | Upper bounds for `RetryFor` and `MaxErrors` |
| `workflow_runs_max` | int | Unfinished workflow runs per tenant (§2.8) |
| `breaker_failures`, `breaker_window_seconds`, `breaker_failure_ratio_bp`, `breaker_cooldown_seconds` | int | Circuit-breaker thresholds (§2.4). Ratio in basis points. |
| `storage_location_kind` | `shared` / `dedicated` | Eligibility for a dedicated bucket (COR-34). Lanes have no plan column: a dedicated lane is an operator tool first (Q49, §2.5). If Q49 makes it a plan feature, a `queue_lane_kind` column is added the same way. |
| `storage_quota_bytes`, `storage_objects_max` | bigint | Quotas |
| `max_file_bytes` | bigint | Largest single file |
| `allowed_file_types` | text[] | Allowed type groups (`image`, `document`, `audio`, `archive`, …), checked on the file's bytes |
| `storage_writes_per_minute` | int | Write rate limit |
| `schedules_max`, `schedule_min_interval_seconds`, `schedule_fanout_max` | int | Tenant-defined scheduled work (§2.8) |
| `db_statement_timeout_ms` | int | Applied to the tenant's database role (§2.4) |
| `version` | bigint | Incremented on every change |
| `updated_by`, `updated_at`, `created_at` | | |

**`core_tenant_infra`** — one row per tenant, created by `ProvisionTenant` (ADR-0007 §5.1).

| Column | Meaning |
|---|---|
| `tenant_id` | FK `core_tenants`, unique |
| one **nullable** column per limit of `core_plan_infra` | `null` = inherit from the plan |
| `module_overrides` | `jsonb`, nullable, sparse per-module overrides, for example `{"assessment": {"job_concurrency": 16}}` for an exam window. JSON only for this sparse case. |
| `override_reason` | Required when any override is set |
| `override_expires_at` | Nullable. An expired override is ignored without a write, so temporary boosts end on their own. |
| `storage_location_id` | FK `core_storage_locations`, nullable = the platform's default shared location for the tenant's region |
| `storage_move_state` | `stable`, `copying`, `verifying`, `switched`, `cleanup` (§3.6, `state-machines.md` §9.3) |
| `storage_move_from_id` | FK `core_storage_locations`, nullable, the previous location during a move |
| `version` | bigint, incremented on every change (optimistic concurrency for the console form) |
| `updated_by`, `updated_at` | |

**`core_queue_lanes`** — lane registry. A lane is a set of queues served by its own worker deployment.

| Column | Meaning |
|---|---|
| `name` | unique. `shared` (the default lane, always present), `p<n>` (a pooled premium lane for several heavy tenants), or `t<tenant id>` (a lane for one tenant). Never the slug. |
| `kind` | `shared`, `pooled`, `dedicated` |
| `modules` | text[]: the modules whose queues exist for this lane |
| `status` | `provisioning`, `active`, `draining`, `retired` |
| `deployment_ref` | The worker deployment that serves it (Cloud cluster or Kubernetes `Deployment` name) |
| `max_tenants` | Cap for pooled lanes |
| `last_heartbeat_at` | Updated by the lane's workers through the metrics flush (§4.3). The console refuses to assign tenants to a lane without a recent heartbeat. |

**`core_tenant_lanes`** — lane assignment per tenant and module. No row = the `shared` lane.

| Column | Meaning |
|---|---|
| `tenant_id`, `module` | unique together |
| `lane_id` | FK `core_queue_lanes` |
| `previous_lane_id` | Nullable, during a move |
| `state` | `active`, `moving` (§2.5, `state-machines.md` §9.2) |
| `switched_at`, `drained_at` | |

**`core_tenant_queue_states`** — circuit breaker and operator pause, per tenant and scope.

| Column | Meaning |
|---|---|
| `tenant_id`, `scope` | unique together. `scope` is a module name or `database` (the tenant's database, all modules). |
| `state` | `closed`, `open`, `half_open`, `paused` (`state-machines.md` §9.1) |
| `reason` | `failures`, `timeouts`, `database_unavailable`, `schema_behind`, `operator` |
| `opened_at`, `retry_at`, `trip_count`, `last_error_code` | `last_error_code` is a platform-defined reason code (below), never an error text (D21) |
| `changed_by` | `system` or `operator:<id>` |
| `version`, `updated_at` | |

**`core_failed_jobs`** — per-tenant index of permanently failed jobs. The payload stays in the framework's `failed_jobs` table (central, ADR-0008 §1.1). The index lets the console list, retry and forget per tenant without reading payloads.

| Column | Meaning |
|---|---|
| `job_id` | unique; the framework job ID |
| `tenant_id` | Nullable: a job that failed before a tenant was known (F-001 AC-6.3) is a platform failure |
| `module`, `lane`, `job_name`, `connection`, `queue` | |
| `error_code` | A platform-defined reason code: `timeout`, `panic`, `undecodable`, `missing_tenant`, `database_unavailable`, `schema_behind`, `external_service`, `validation`, `retry_window_ended`, `unknown`. Classified from the error type (`queues.md#events`) and from Core sentinel errors. **No error text and no payload are stored here**; the full error stays in the framework's `failed_jobs` row, the logs and the traces, for developers. |
| `critical` | true for job types in the critical class (§2.4) |
| `idempotent_retry` | true when the job type declares that a retry is safe (§2.7). Bulk retry includes only these. |
| `quarantined` | true when the failure was a panic, a timeout, an undecodable payload, or a breaker trip (§2.4). Quarantined jobs are never retried in bulk. |
| `failed_at`, `retried_at`, `retried_by`, `forgotten_at`, `forgotten_by` | |

Index `(tenant_id, failed_at desc)`.

**`core_tenant_queue_metrics`** — aggregates pushed by workers (§4.3).

| Column | Meaning |
|---|---|
| `tenant_id`, `module`, `lane`, `bucket_start` (5-minute bucket) | unique together |
| `dispatched`, `started`, `succeeded`, `failed`, `released`, `spilled`, `delayed` | counts (`delayed` = bulk dispatches pushed back at the hard backlog, §2.2) |
| `duration_ms_sum`, `duration_ms_max`, `db_acquire_errors` | |

Retention 14 days (a daily prune task). Daily totals go to `core_tenant_usage` (`jobs_processed`, `jobs_failed`), which is the long-term store (ADR-0007 §4(a)).

**`core_storage_locations`** — where tenant files live. The same idea as `core_db_clusters` (ADR-0008 §7.3).

| Column | Meaning |
|---|---|
| `name` | unique, for example `shared-sg`, `shared-vn`, `t42` |
| `kind` | `shared`, `dedicated` (and `byo` only if the product owner puts it in scope, see §3.7) |
| `private_disk`, `public_disk` | **Configured** disk names (§3.1). `public_disk` nullable. |
| `bucket`, `region`, `cdn_url` | Informational, for the console |
| `credentials_ref` | Where credentials come from: `role` (the process's IAM role) or `env:<VAR_PREFIX>`. Never a secret. |
| `dedicated_tenant_id` | Nullable |
| `status` | `active`, `degraded`, `read_only`, `retired` |
| `accepting_new` | |

**`core_tenant_storage`** — the fast-path usage counter for quota checks.

| Column | Meaning |
|---|---|
| `tenant_id` | unique |
| `bytes_used`, `objects_used` | Committed usage |
| `bytes_reserved` | Uploads in progress (§3.3) |
| `reconciled_at`, `drift_bytes` | Last nightly recount against the ledger (§3.3) |

#### 1.2 Resolution

```
effective(field) = clamp( override(field)            if set and override_expires_at is null or in the future
                          else plan(field),
                          platform_floor(field), platform_ceiling(field) )
module field     = module_overrides[module][field] ?? effective(field)
lane(module)     = core_tenant_lanes row ?? "shared"
location         = storage_location_id ?? default shared location for the region of the tenant's DB cluster
```

- **Platform ceilings and floors** are read once in `configure` from the environment (`TENANT_CEILING_JOB_CONCURRENCY`, …, `configuration.md#reading-environment-variables`). An override can never exceed them. This stops a typo in the console from giving one tenant every worker slot.
- A tenant in `suspended`, `cancelled` or `purged` has an effective job concurrency of 0 except for Core system jobs (export, purge, metering), which keeps `state-machines.md` §1.1 true.
- The house tenant (ADR-0007 §2) has its own internal plan row like any other plan.

#### 1.3 Caching, versioning and propagation

- A Core service, **`TenantProfiles`**, built in `services.New` (`services.md`), resolves profiles. It reads the cache key `t:{id}:infra` (TTL 60 s), and on a miss reads both rows from the central database (on the `central` connection, ADR-0008 §3.4) and stores the resolved profile with both versions. It keeps a per-process memo for 15 s behind a mutex (`services.md#shared-state-and-concurrency`), so a job does not make a cache round trip each time.
- **Change path** (console): `update ... set ..., version = version + 1 where tenant_id = ? and version = ?` in one central transaction, which writes the platform audit (`core_platform_audit`, `data` = before, after, version) in the same transaction. A zero-row update means the form was stale: the operator reloads. After the commit, the service deletes `t:{id}:infra` (never inside the transaction: on the `database` store a cache write joins the transaction, `cache.md#the-database-store`).
- **Propagation bound:** a tenant override reaches every process in at most 15 s (memo). A plan change reaches every tenant of the plan in at most 75 s (cache TTL plus memo), without a fan-out of deletes.
- **Emergency state** (breaker and pause, §2.4) is read through its own key `t:{id}:breaker:{scope}` with a 5 s memo, so a pause takes effect within 5 s.
- **Database-side settings** (`db_statement_timeout_ms`) are applied by a Core job that runs `ALTER ROLE t_<id>_app SET statement_timeout = ...` as `tenant_provisioner` (ADR-0008 §3.2) when the value changes and at provisioning (B21).

### 2. Queue and worker isolation

#### 2.1 Lanes and queue names

A **lane** is a set of queues and the workers that serve them. Every module has, on each lane, three queues:

| Queue | Shared lane | Lane `<L>` | Used for |
|---|---|---|---|
| high | `<module>-high` | `<module>-high-<L>` | The job's own high-priority default (unchanged from ADR-0006) |
| main | `<module>` | `<module>-<L>` | Default |
| low | `<module>-low` | `<module>-low-<L>` | Spill-over (§2.3) and jobs of a tenant whose breaker is open |

- Names use only letters, digits and hyphens, because SQS queue names allow nothing else besides underscores and the `.fifo` suffix. That rules out names such as `commerce.t42`.
- **Control-plane queues are never throttled by a tenant.** Today `worker-core` serves `core-high,core` for both control-plane jobs (provisioning, suspension, purge, billing, fan-out, ADR-0007 §1) and tenant-triggered Core work (mail, notifications, timeline, ADR-0006 §1). A tenant that sends 100,000 emails would then sit in front of a suspension. This ADR splits them (an amendment to ADR-0006 §1; the product owner's confirmation is still open, further point 2):
  - `core-high`, `core`: **control-plane jobs only**. No tenant limit applies, no tenant can fill them, and they stay on the shared lane. A guard checks that tenant-triggered Core job types do not default to these queues.
  - `core-tenant-high`, `core-tenant`, `core-tenant-low`: tenant-triggered Core work, treated like a module (`<module>` = `core-tenant` in the names above), with every per-tenant limit.
  - Per-tenant system work started by the control plane (export, purge, metering, storage reconciliation) runs as control-plane jobs, bypassing tenant limits, but one tenant at a time inside `tenancy.Run` (ADR-0007 §4).
- `broadcasts` stays a shared lane only (ADR-0006 §1).
- Shared worker: `./app queue:work --queue=commerce-high,commerce,commerce-low --concurrency=16`. Priority order means `-low` runs only when the higher queues are empty (`queues.md#worker-options`). A small extra deployment, `worker-commerce-low` (`--queue=commerce-low --concurrency=2`), guarantees that spilled jobs always make progress.
- Dedicated lane worker: one deployment **per lane, serving all of the lane's modules**, for example `./app queue:work --queue=commerce-high-t42,learning-high-t42,commerce-t42,learning-t42,commerce-low-t42,learning-low-t42 --concurrency=8` with `APP_LANE=t42`. One deployment per tenant, not per tenant and module, keeps the cost floor low.

#### 2.2 The Core dispatcher

Module and Core code dispatch tenant work only through the Core dispatcher in the `tenancy` package:

- `tenancy.Dispatch(ctx, job)`, `tenancy.Bulk(ctx, jobs)`, and chain and batch helpers that return a `*queue.Queue` already set with `OnQueue` (`go doc go.laravel.com/queue Queue`);
- `tenancy.StartWorkflow(ctx, wf)` and `tenancy.StartWorkflowOnce(ctx, key, wf)`, which add `workflow.Attribute("tenant", id)` and `OnQueue(lane queue)` (`go doc go.laravel.com/workflow PendingStart`).

Admission, in order:
1. The job's `TenantID` must be set, and equal the context's tenant when the context has one (F-001 AC-1.6, AC-6.2). Otherwise the dispatch fails and nothing is queued.
2. Read the profile and the breaker state.
3. Read the job's **class**: an optional method `TenantJobClass()` returns `tenancy.Critical`, `tenancy.Standard` (the default) or `tenancy.Bulk` (imports, re-indexing, mass mail). The critical list is in §2.4.
4. Choose the queue: the job's default queue name (`JobOptions().Queue`, `queues.md#job-options`) mapped onto the tenant's lane for that module (§2.1). **Critical jobs always go to the `-high` queue of their lane and skip steps 5 and 6.** For other jobs, if the breaker is `open` or `paused`, or the tenant's pending count on the main queue is at or above `backlog_soft`, use the `-low` queue of the same lane and count a `spilled` dispatch.
5. If the job is a **bulk** job and the pending count is at or above `backlog_hard`, dispatch it to `-low` **with a delay** (`queue.Delay`, `queues.md#connections-queues-and-delays`) that grows with the excess (1 minute per `backlog_soft` jobs above the hard backlog, at most 1 hour), and count it as `delayed`. **Nothing is refused or dropped** (D24 rule 1). The handler may tell the user that the work is queued and will take longer (what the tenant sees: Q50).
6. `cache.IncrementOrAdd(ctx, "t:{id}:pending:{module}:{lane}", 1, time.Hour)` (`cache.md#counters`), then `queue.OnQueue(q).Dispatch(ctx, job)`. Timers (`queue.DelayUntil`) and critical jobs are not counted: they are not backlog.

The pending counter is **approximate**: the middleware decrements it on attempt 1 (§2.4); a lost decrement (a cleared queue, a crash between push and count) is forgotten when the key expires after an hour without new dispatches. It fails open, which is acceptable for a fairness cap that is not a correctness rule.

**Delivery in two steps (noted on acceptance, 2026-12-03).** F-001a ships this dispatcher **without limits**: `tenancy.Dispatch`, `tenancy.Bulk`, `tenancy.StartWorkflow` and `tenancy.StartWorkflowOnce` apply admission step 1 only, then call the queue or workflow directly on the job's default queue (F-001 architecture D-17, guard `tests/architecture/dispatch_test.go`). COR-29 adds steps 2 to 6, the job classes and the chain and batch helpers inside the same functions, so module call sites do not change.

**Queued listeners** are pushed by the event system, not by the dispatcher (`events.md#queued-listeners`). They use the module's shared lane and get every execution-time limit of §2.4, but no dispatch-time admission. Rule: a queued listener does little work, or dispatches a job through `tenancy.Dispatch`. Lane routing for listeners through `JobOptions` is B19.

#### 2.3 Fairness on a shared lane

No queue backend shares one queue fairly among tenants (`queues.md#drivers`). SQS FIFO message groups would serialise per tenant, but FIFO queues cannot delay jobs (`queues.md#fifo-queues`), and module queues must delay (`state-machines.md` §0). Fairness is therefore made of four caps:

| Mechanism | Where | Effect |
|---|---|---|
| Concurrency slots | Middleware (§2.4) | At most `K` jobs of one tenant run at once in one module, on all replicas together. With `worker-commerce` at 10 replicas × 16 = 160 slots and `K = 4`, one tenant holds at most 2.5 % of the module's capacity. |
| Rate limit | Middleware | At most `jobs_per_minute_per_module` attempts start per minute |
| Spill-over | Dispatcher | A tenant above its soft backlog keeps adding jobs only to `-low`, so the main queue holds at most `backlog_soft` of its jobs, and other tenants' jobs are never behind more than that |
| Hard backlog | Dispatcher | Bulk work above `backlog_hard` is delayed, not refused |

A job that cannot get a slot or is over the rate limit is **released** with a short jittered delay (5 to 15 s). It goes back behind other tenants' jobs. The cost is wasted reservations: at most about `backlog_soft / release delay` per second for one tenant (for example 2,000 / 10 s = 200 per second, spread over the replicas). The soft backlog keeps this bounded; tune it with load tests.

#### 2.4 Execution: `tenancy.Job` middleware

ADR-0008's `tenancy.Job(j.TenantID)` grows into this sequence (`queues.md#defining-middleware`). The module comes from `queue.AttemptOf(ctx).Queue()` and the lane naming of §2.1.

1. **No tenant** → `queue.Fail(ErrMissingTenant)` (F-001 AC-6.3).
2. **Attempt 1** → decrement the pending counter.
3. **Tenant status and entitlement** (ADR-0005 §7, `state-machines.md` §1.1) → `queue.Delete()` for a module that is no longer entitled; `queue.Release` for a suspended tenant's non-system jobs, until `RetryFor` ends them.
4. **Breaker**: scope `database` or the module is `open` or `paused` → `queue.Release(until retry_at, at most 15 min)`. No slot is taken and no database connection is opened. `half_open` → only one probe job at a time (a lock `t:{id}:probe:{scope}`), others release. **Critical jobs skip this step** (below).
5. **Rate limit**: `rate.Attempt(ctx, "tenant:{id}:jobs:{module}", rate.PerMinute(n))`; the `*rate.TooManyAttemptsError` is returned as is, which releases the job (`rate-limiting.md#outside-a-request`). Critical jobs skip this step.
6. **Concurrency slot**: try `cache.Lock(ctx, "t:{id}:slot:{module}:{k}", ttl).Acquire(ctx)` for `k` in `0..K-1`, starting at a random `k`; also check the total slot count across modules. None free → `queue.Release(jitter)`. `ttl = max_job_timeout + 30 s`, so a crashed worker's slot frees itself (`cache.md#managing-locks`). The slot is released with `lock.Release(ctx)` after step 9. Critical jobs use a separate small pool, `t:{id}:critical:{k}` (`k < 2`), so normal work can never hold the slots that critical work needs.
7. **Tenant timeout**: `ctx` gets a deadline of `max_job_timeout` from the profile. The job's own `Timeout` (default 60 s) still applies and is usually shorter; the profile can only shorten it (`queues.md#job-options`).
8. **`tenancy.Run`** (ADR-0008 §2.3). `ErrTenantDatabaseUnavailable` or `ErrTenantSchemaBehind` → record a `database` breaker failure and `queue.Release(backoff)`. Not an error attempt, so `MaxErrors` is not consumed by an outage of the tenant's own database (B15).
9. **`next(ctx)`**. On success: breaker success (closes a `half_open` breaker). On error: breaker failure for the module, cache `jobs:{job id}:tenant` = tenant ID for 7 days (for the failed-job index, §2.7), and return the error so the framework retries or fails the job.
10. Record metrics (§4.3).

Two job-option rules make this safe, and the job registry guard (ADR-0008 §9.3) checks them by calling `JobOptions()` on a zero value of each tenant job type:
- Tenant jobs set **`RetryFor` and `MaxErrors`**, because releases count toward `Tries` (`queues.md#releasing-deleting-and-failing`). `RetryFor` and `MaxErrors` are clamped to the profile.
- Tenant jobs carry plain IDs, never `queue:"model"` fields (ADR-0008 §4, B4).

**Circuit breaker.** Failures are counted in `t:{id}:fail:{scope}:{window}` and successes in a sibling counter (`cache.IncrementOrAdd`). The breaker opens when, in `breaker_window`, failures ≥ `breaker_failures` and the failure ratio ≥ `breaker_failure_ratio_bp`, or after 3 consecutive `database_unavailable` results. Opening is a compare-and-set on `core_tenant_queue_states` plus the cache key, and dispatches `core.TenantQueueTripped{TenantID, Scope, Reason}`, whose listener alerts operators. After `breaker_cooldown` it moves to `half_open`; one success closes it, one failure reopens it with the cooldown doubled (capped at 1 hour). `paused` is set and cleared only by an operator. Transitions: `state-machines.md` §9.1.

Effects for other tenants: an open breaker **frees slots** (step 4 runs before step 6), opens no database connection, and sends new work to `-low`. The tenant's own jobs wait; they are not lost. A pause longer than a job's `RetryFor` turns it into a failed job, which the operator can retry per tenant after the fix. Over-limit work is therefore always **delayed, never dropped** (D24 rule 1): a release keeps the job on the queue, and a job whose retry window ends lands in the failed-job index, from which it can be retried.

**Critical work is never paused (Q50).** Job types in the critical class skip the breaker, the rate limit and the normal slot pool, go to the `-high` queue, and keep their reserved critical slots. An operator pause does not hold them either. Only two things can still stop a critical job, and neither is a pause: the tenant's database being unreachable (`tenancy.Run` fails, the job is released with backoff and runs as soon as the database is back, ADR-0008 §3.1), and the tenant's lifecycle status (`state-machines.md` §1.1, which already lets inbound payment webhooks through for a suspended tenant). Proposed default critical list, to confirm in Q50:

| Critical work | Module | Why |
|---|---|---|
| Recording a payment result from a provider webhook or return URL (capture, failure) | Commerce | Money has moved; the order must reflect it |
| Fulfilment after payment: `OrderPaid` consumers that grant course enrollment and attempt grants | Commerce, Learning, Assessment | The customer has paid for access |
| Refund execution steps already started, and their status updates | Commerce | A half-done refund must finish |
| Stock reservation expiry and release timers | Commerce (Warehouse) | Held stock blocks other buyers |
| Assessment attempt deadline jobs | Assessment | The timer must close attempts (`state-machines.md` §7) |
| The order confirmation and payment receipt email (one per paid order, ADM-04) | Core (`core-tenant`) | The buyer's proof of purchase |
| Password reset and email verification mail | Core (`core-tenant`) | People must be able to sign in |
| Control-plane system jobs for one tenant (provisioning, export, purge, metering) | Core (`core`) | Never subject to tenant limits at all (§2.1) |

The critical class is declared on the job type in code, never chosen at dispatch, and the job registry guard lists every critical type so that review sees the list grow. Critical jobs must be cheap and idempotent; a module that marks bulk work as critical defeats the protection, which the review checklist names.

**Poison jobs and quarantine.** A job that panics (`*queue.PanicError`), times out (`*queue.TimeoutError`), or cannot be decoded (`*queue.UndecodableError`) fails permanently once `MaxErrors` is reached (`queues.md#events`), and is indexed with `quarantined = true`. Quarantined jobs are never included in a bulk retry. Repeated poison jobs of one tenant trip that tenant's breaker like any failure.

**Platform-wide failure.** When more than 20 % of the tenants active on a module trip within one window, the trips are a module incident, not tenant incidents: the listener raises one platform alert and the breakers still contain the load. Operators then pause the module queue with `queue:pause` (`queues.md#pausing-queues`) or roll back.

**Database statement timeout.** `db_statement_timeout_ms` is set on the tenant's database role (§1.3), so a runaway query is stopped by PostgreSQL for web and workers alike (ADR-0004 §5).

#### 2.5 Dedicated lanes and moves

- **Who (COR-33, R3):** an **operator tool first** (Q49): the operator moves a heavy tenant, or a tenant in an exam window, to a pooled or dedicated lane. Whether a plan may include a dedicated lane is Q49. Pooled lanes `p<n>` give heavy tenants capacity apart from the shared lane without one deployment each. Until COR-33, every tenant is on the shared lane, with the caps of §2.3 and §2.4 (COR-29, MVP).
- **Creating a lane is a deploy-level change, on purpose:** infrastructure-as-code creates the SQS queues `<module>[-high|-low]-<L>` for the lane's modules, the worker deployment with `APP_LANE=<L>`, and its autoscaler (§7). The operator then registers the lane in the console (`provisioning`), and it becomes `active` when its workers' first heartbeat arrives. The console never creates infrastructure.
- **Moving a tenant (switch, then drain).** `state-machines.md` §9.2.
  1. Preconditions: the target lane is `active`, has a heartbeat within 5 minutes, serves the module, and has room (`max_tenants`).
  2. **Switch:** one central transaction sets `core_tenant_lanes.lane_id` to the target, `previous_lane_id` to the old lane and `state = moving`, bumps the profile version and audits. After commit the profile cache is cleared. New dispatches go to the new lane within 15 s.
  3. **Drain:** jobs already on the old lane are **not moved**; the old lane's workers run them. Concurrency slots are per tenant and module, not per lane, so the tenant never gets double capacity during the move. Workflow runs keep the queue they started on (`workflows.md#starting-runs`) and finish on the old lane.
  4. **Done:** when the tenant's pending counter on the old lane is 0 and no dispatch went there for an hour, `state = active`, `drained_at` set. Delayed jobs (timers) on the old lane still fire there later. That is why a **lane is retired** only when `Sizes(...)` for all its queues reports `Total() = 0` and no tenant is assigned (`queues.md#counting-jobs`, B14).
  - No job is lost and no tenant is paused. Order across lanes is not guaranteed, which is acceptable because no module relies on queue order (state transitions are compare-and-set, `state-machines.md` §0).
  - "Drain, then switch" was rejected: it would pause the tenant's dispatches until a queue holding other tenants' jobs drains, and delayed timers can keep it from ever draining.
- **What stays shared** even on a dedicated lane: the queue service (SQS), the central database (failed jobs, workflow store, registry), Redis (locks, rate limits, cache), the scheduler, queued listeners (§2.2), `core-*` and `broadcasts` queues, the tenant's database cluster unless it is also dedicated (ADR-0008 §7.3), and the object storage service unless the tenant has a dedicated bucket.

#### 2.6 Connection budget

The global slot cap bounds the load on each tenant database whatever the replica count:

```
in-flight worker transactions on t_<id>   ≤  job_concurrency_total(tenant)          (slots, all replicas)
                                           +  workflow steps running for the tenant (bounded by workflow_runs_max)
worker process, tenant connections in use ≤  min(--concurrency, TENANT_POOLS_MAX)   (one connection per running job)
worker process, client connections        =  DB_MAX_CONNECTIONS + MaxConnections(central)
                                           +  open_tenant_pools × TENANT_DB_MAX_CONNECTIONS  (ADR-0008 §7.1)
```

- Worker roles set `TENANT_POOLS_MAX ≥ --concurrency` and `TENANT_DB_MAX_CONNECTIONS = min(3, job_concurrency_per_module)`.
- PgBouncer holds `default_pool_size = 2` server connections per tenant database (ADR-0006 §3). A tenant with `job_concurrency_total` above about 4 queues in PgBouncer. Tenants with high caps need a larger per-database pool (B21) or a dedicated cluster (ADR-0008 §7.3).
- Every scaling change still recomputes the ADR-0006 §3 budget, now with the lane deployments as extra roles.

#### 2.7 Failed jobs per tenant

- **Where they live:** the framework's `failed_jobs` table on the **central** database (`DB_QUEUE_FAILED_CONNECTION` = the `central` connection, ADR-0008 B10). Payloads carry `TenantID` (ADR-0008 §4).
- **Index:** a Core listener on `queue.JobFailed` reads `jobs:{job id}:tenant` (written by the middleware, §2.4 step 9) and writes `core_failed_jobs` with module, lane, the reason code classified from `e.Err`, and the job type's `critical` and `idempotent_retry` flags. `JobFailed` fires after the job is recorded (`queues.md#retries-and-timeouts`, `#events`). A failure with no cached tenant is indexed with `tenant_id = null`.
- **Console actions per tenant (COR-31, R2):** retry one (`queue.From(ctx).Failed().Find` then `queue.Retry`), retry all failures of a tenant that are neither quarantined nor without `idempotent_retry` (a Core job, in pages of 100), forget one (`Failed().Forget`), flush a tenant's failures (forget each indexed ID). Retries re-dispatch onto the original queue (`go doc go.laravel.com/queue Retry`); if the tenant has since moved lane, the dispatcher is not involved, so a retried job runs on the old lane's queue, which still has workers until it is retired.
- **Retries must be idempotent.** A retried job runs again from the start, possibly after part of its work was done. Every job that touches orders, payments, refunds or enrollments therefore follows `state-machines.md` §0: compare-and-set transitions, dedupe keys (`core_notification_deliveries.dedupe_key`, provider idempotency keys that include the tenant, ADR-0008 §4), and no side effect before its guard. A job type declares `IdempotentRetry() bool`; the job registry guard requires `true` for every critical job and for every job in a module's money or access paths, and the console's bulk retry skips the others (they can be retried one by one, with a confirmation that names the job type).
- **Operators never see payloads or error texts** (D21, ADR-0007 §4): the console shows job name, module, lane, time, attempt count and the reason code (§1.1). Full errors stay in `failed_jobs`, logs and traces, for developers. Developers must still not put personal data in job errors (checklist bullet in `AGENTS.md`, Action item 13).
- **Retention:** `queue:flush --hours=336` (14 days) scheduled daily (`queues.md#failed-jobs`) and the index pruned with it.
- **On `QUEUE_CONNECTION=cloud`** failed jobs are kept in the Cloud dashboard, not in `failed_jobs` (`queues.md#laravel-cloud`). The index still fills (the event fires on the worker), but retry and forget must happen in the Cloud dashboard (B13).

#### 2.8 Workflows and scheduled work

- **Workflows.** When the tenant already has `workflow_runs_max` unfinished runs, `tenancy.StartWorkflow` still starts the run, but **delayed** (`workflow.Delay`, `go doc go.laravel.com/workflow PendingStart`) by one minute per run over the cap, at most one hour, so nothing is refused (D24 rule 1). Unfinished runs are counted with a counter incremented at start, decremented by listeners on `workflow.RunCompleted`, `RunFailed`, `RunCancelled`, which find the tenant through `workflow.Find(...).Attributes["tenant"]`, `workflows.md#inspecting-and-cancelling-runs`). Control-plane workflows (`ProvisionTenantDatabase`, `PurgeTenant`, `MoveTenantStorage`) and critical workflows (a refund already started, carrier booking after payment) are exempt. Step bodies keep calling `tenancy.Run`; when the tenant's `database` breaker is open they return `workflow.RetryAfter(retry_at, err)`, which suspends the run without holding a worker (`workflows.md#retries-and-timeouts`). That still uses a try, so infrastructure-facing steps set higher `workflow.Tries`. Failed runs per tenant: `Store.List(ctx, Filter{Status: failed, Attributes: {"tenant": id}})`; retry with `Workflows.Retry`, cancel with `workflow.Cancel`.
- **Tenant-defined schedules** (scheduled CMS publishing, report emails, later CRM sequences) are rows in module tables in the tenant database, limited by `schedules_max` and `schedule_min_interval_seconds` when they are saved (validation through a Core contract that reads the profile).
- **Fan-out with isolation.** The scheduler only pushes one queued job per module per tick: `s.Job(jobs.FanOutDue{Module: "cms"}).EveryMinute().OnOneRunner().WithoutOverlapping()` (`scheduling.md#scheduling-queued-jobs`, `#running-on-one-runner`, `#preventing-overlap`). That job, a control-plane job on the `core` queue (it reads only the central registry), lists eligible tenants from the central registry in pages and, **for each tenant separately**, calls `tenancy.Dispatch` with a random delay of up to 30 s to spread the load. An error for one tenant is logged and counted, and the loop continues. Tenants whose breaker is open still get their jobs, which the dispatcher sends to `-low` and the middleware holds until the breaker closes, so a due schedule is late, never lost. Timer sweeps in the critical class (stock expiry, attempt deadlines) are dispatched as critical jobs. Each per-tenant job is limited by `schedule_fanout_max` and by every rule of §2.4. A tenant's slow or failing schedule therefore never delays another tenant's.

### 3. File storage isolation

#### 3.1 Locations and the Core files service

- Every storage location is a **configured disk** (`cfg.Filesystems.Disks`, `filesystem.md#configuration`): the shared ones (`tenant-private`, `tenant-public` per region) and each dedicated one, built in `configure` from a list in the environment (`TENANT_STORAGE_LOCATIONS=t42,...` with `T42_BUCKET`, `T42_REGION`, …). Configured disks support `URL` and `TemporaryURL` without doubt. Runtime-built disks (`storage.From(ctx).Build`) are not used for locations until the doc contradiction is resolved (B16). Adding a dedicated bucket is therefore a configuration change plus a rollout, like a dedicated lane.
- **The Core files service** (the `files` package; the `StoreFile` contract in `domain-model.md` §3.4) is the only code that touches tenant files. It reads the tenant from `tenancy.FromContext(ctx)` (never from a parameter, ADR-0008 §3.4), resolves the location from the profile, and prefixes every path with `tenants/{id}/`, **in shared and dedicated buckets alike**, so F-001 AC-9.2 stays true and a move between buckets keeps every key. The framework also rejects paths with `..` or a leading `/` (`fs.ErrInvalid`, `go doc go.laravel.com/storage`), which covers F-001 AC-9.4 twice.
- Module code never imports `go.laravel.com/storage` and never names a disk (a new guard in `tests/architecture`, Action items).
- `core_files` (tenant database) keeps `path` (the full key, `tenants/{id}/...`) and a logical `disk` value (`private` or `public`). The physical bucket comes from the tenant's location. A move between locations rewrites no rows.
- Every storage call gets a context deadline (10 s for metadata, longer for streams), because S3 timeouts and retries are not documented (B18). A location whose calls keep failing is marked `degraded`, and the service fails fast for that location for 30 s instead of tying up requests and workers.

#### 3.2 Credentials, signed URLs and public files

- **Shared buckets:** the application authenticates with its IAM role (default credential chain, `filesystem.md#aws-credentials`). Bucket policies block public access on the private bucket, require TLS, and allow only the platform's roles. Isolation **between tenants inside a shared bucket is enforced by the application** (the files service and the guard), not by IAM. This is weaker than the per-tenant database roles of ADR-0008, and the ADR says so plainly. Per-tenant IAM through STS session policies scoped to `tenants/{id}/*` is a later option (Options considered, revisit trigger).
- **Dedicated buckets** have their own credentials (`credentials_ref`) and bucket policy. That limits out-of-band access (a leaked key reaches one tenant), but inside the application process the files service is still the control.
- **Temporary URLs** (`storage.TemporaryURL`, `filesystem.md#temporary-urls`) are issued only after the handler's authorisation. Lifetime 5 minutes for downloads (maximum 1 hour). Private files never get public URLs.
- **Public files** go to the location's public disk under `tenants/{id}/public/...`, served through the CDN (`URL` = CDN domain, `filesystem.md#s3-compatible-disks`). Storefront custom domains load assets from the CDN domain, not from the tenant's domain.

#### 3.3 Quotas, metering and enforcement

- **Ledger:** `core_files` in the tenant database is the source of truth (sum of `size_bytes`, count). **Fast counter:** `core_tenant_storage` in central.
- **Upload through the application:** validate type (by bytes, using `Upload.Extension()`, `filesystem.md#file-uploads`; never `MimeType`, which the docs warn against) and `max_file_bytes`; reserve with one atomic update `update core_tenant_storage set bytes_reserved = bytes_reserved + :n where tenant_id = :t and bytes_used + bytes_reserved + :n <= :quota and objects_used < :max_objects`; zero rows → `ErrStorageQuotaExceeded` (422, a clear message, an upgrade hint). Then write the object, insert `core_files`, and move the reservation to `bytes_used`. On failure, delete the object and release the reservation.
- **Direct browser uploads** (`TemporaryUploadURL`): the signed request does not bound the size (`go doc go.laravel.com/storage SignedRequest`, B17). So the service reserves the declared size, signs a URL under `incoming/tenants/{id}/{uuid}` (a separate top-level prefix so one bucket lifecycle rule deletes leftovers after 24 hours), and a confirm step reads `Metadata`, refuses (deletes) anything larger than declared or than `max_file_bytes`, then `Move`s it into `tenants/{id}/...` and settles the reservation.
- **Rate:** writes are limited with `rate.Attempt(ctx, "tenant:{id}:storage:writes", rate.PerMinute(n))`.
- **Overage policy (Q51, recommended):** warnings to the tenant owner at **80 %** and at **100 %**; at 100 %, **new uploads are blocked**; **reads are never blocked**; **nothing is ever deleted** automatically; deletes keep working so the tenant can free space. After a downgrade, a tenant above the new quota can only delete until it is under (SIGN-09 and COR-09 already refuse or defer such downgrades). Blocking an upload is not "dropping work": the user is told at once and nothing was accepted.
- **Files written by background jobs** (generated invoices, exports, certificates) when the tenant is at 100 %: a critical job's file (an invoice or a receipt) is written anyway and counted, so the quota never breaks a paid flow; a non-critical job's write fails with `ErrStorageQuotaExceeded`, which the job turns into a release with a long delay, so the work waits for space instead of being dropped (Q50 decides what the tenant sees).
- **Metering and reconciliation:** a nightly per-tenant job (fan-out as §2.8) sums the ledger inside `tenancy.Run`, corrects `core_tenant_storage` (recording `drift_bytes`), and writes the meters `storage_bytes` and `storage_objects` to `core_tenant_usage` (ADR-0007 §4(a), domain-model A-6). A weekly job lists `tenants/{id}/` with `AllFiles` and deletes objects older than 24 hours that have no ledger row (orphans from crashes).

#### 3.4 Purge, export, backup

- **Purge (COR-16, ADR-0008 §6.3 step 3):** `DeleteDirectory("tenants/{id}")` on the private and public disks of the current location (and the previous one during a move), plus `incoming/tenants/{id}`, as idempotent `run.Do` steps; then a CDN invalidation of the prefix (provider API, outside the framework). A dedicated bucket is emptied by the workflow and deleted by infrastructure-as-code afterwards.
- **Export (COR-15):** the export workflow streams each ledger file with `ReadStream` into the archive (`filesystem.md#streaming-large-files`).
- **Backup:** bucket versioning with noncurrent versions expiring after 35 days (Q36, the same horizon as database backups, ADR-0006 §9), and cross-region replication of the shared buckets. A purged tenant's files are therefore gone from every store within 35 days, which the deletion record states. Restoring one tenant's files means restoring the noncurrent versions under its prefix (runbook).

#### 3.5 Throttling and outages

S3 limits request rates per key prefix, so `tenants/{id}/` naturally separates tenants' request budgets inside a shared bucket. A dedicated bucket's outage or throttling affects only its tenant: the location is marked `degraded`, that tenant's uploads fail with a clear message, and its jobs that touch files fail and retry. No other tenant's request waits on it, because of the per-call deadlines (§3.1).

#### 3.6 Moving a tenant between locations (COR-34, R3)

A durable workflow, `MoveTenantStorage{TenantID, ToLocationID}` (`StartOnce` key `tenants.<id>.storage-move`, `workflows.md#starting-a-run-once`), on the `core` queue. States in `core_tenant_infra.storage_move_state` (`state-machines.md` §9.3):

1. `copying`: set `storage_move_from_id` and the new `storage_location_id` in one transaction. From now on **writes go to the new location**; **reads try the new location and fall back to the old one**; deletes go to both; temporary URLs are signed on whichever location has the object. (The documented `config.ReadThroughDisk` gives the same behaviour for configured disks, `filesystem.md#read-through-disks`; the service does it itself so URLs keep working, B16.) The workflow walks the ledger in pages and `CopyToDisk`s each object that the new location lacks (`filesystem.md#copying-and-moving-files`). Each page is a `run.Do`, safe to repeat.
2. `verifying`: compare counts and sizes from the ledger with `Metadata` on the new location.
3. `switched`: reads use only the new location.
4. `cleanup`: after 7 days, an operator confirms with re-authentication, and the workflow deletes the old prefix.
5. `stable`.

No downtime, no lost write. The same workflow moves a tenant from a dedicated bucket back to a shared one.

#### 3.7 Bring-your-own bucket (BYO)

**Not in scope** for this ADR: COR-35 is tagged "Later", and Q48 recommends waiting until an enterprise contract needs it. A client-owned bucket means the client can delete, lock or change our objects, holds its own backups beyond our purge promise (COR-16), and turns their account's policy changes into our incidents. When it comes, it fits the model as `kind = byo` in `core_storage_locations`, with its own credentials and the same move workflow (§3.6), with a contract stating that purge, backup and availability are shared responsibilities.

### 4. Control-plane console (`admin.<domain>`)

**Rule (D21, D24 rule 5):** every screen shows counts, states, timings, configuration and reason codes. No screen shows a job payload, an error text, a workflow input or output, or a file's name or contents. Phasing: the profile and quota views come with COR-28 and COR-30 (MVP), failed jobs with COR-31 (R2), throughput and lane monitoring with COR-32 (R2), lane and bucket moves with COR-33 and COR-34 (R3).

#### 4.1 What operators see per tenant (tab "Infrastructure")

| Item | Source |
|---|---|
| Effective profile, with each value's origin (plan, override with reason and expiry, platform ceiling) and version | `TenantProfiles` |
| Lane per module, move state | `core_tenant_lanes`, `core_queue_lanes` |
| Breaker state per scope, reason, retry time, trip count, last reason code | `core_tenant_queue_states` |
| Pending (approximate) per module and lane | Pending counters (§2.2) |
| Running jobs, throughput, failures, releases, spills, delays, p95 and max duration, last 24 hours | `core_tenant_queue_metrics` |
| Failed jobs: job name, module, time, attempts, reason code (index only, no payloads or error texts); failed workflow runs: name, status, step name, time | `core_failed_jobs`; `Store.List` with the tenant attribute (only `RunInfo` status, step names and times are shown, never `Output` or `Error`) |
| Storage used against quota (bytes, objects), location, region, move state, last reconciliation and drift | `core_tenant_storage`, `core_tenant_infra`, `core_storage_locations` |
| Database: status, cluster, schema version and status (ADR-0008 §2.1), `database` breaker, recent pool acquire errors | `core_tenant_databases`, metrics |

Platform views: lanes with queue depth per queue (`queue.From(ctx).Sizes`, `queues.md#counting-jobs`, B14) and heartbeat; the "noisy tenants" list (top tenants by pending, failures, spills and duration in the last hour); storage locations and their status.

#### 4.2 What operators can do

Each action is a Core resource handler on the admin route group (ADR-0007 §1), authorised by a platform ability, and audited in `core_platform_audit` with before and after values.

| Action | Handler package (sketch) |
|---|---|
| Edit plan infrastructure defaults | `handlers/planinfra` (`Edit`, `Update`) |
| Set or clear a tenant override (reason required, optional expiry) | `handlers/tenantinfra` (`Show`, `Edit`, `Update`) |
| Pause or resume a tenant's queues (one module, or all) | `handlers/tenantqueuepauses` (`Store`, `Destroy`) |
| Close a tripped breaker early | `handlers/tenantqueuepauses` `Destroy` (the same "resume") |
| Retry one failed job, forget one | `handlers/tenantfailedjobs` (`Index`, `Destroy`), `handlers/failedjobretries` (`Store`) |
| Retry all non-quarantined, or flush, a tenant's failed jobs | `handlers/tenantfailedjobretries` (`Store`), `handlers/tenantfailedjobflushes` (`Store`) |
| Retry or cancel a tenant's failed workflow run | `handlers/tenantworkflowretries` (`Store`), `handlers/tenantworkflowcancellations` (`Store`) |
| Register a lane, change its status | `handlers/queuelanes` (`Index`, `Show`, `Create`, `Store`, `Update`) |
| Move a tenant's module to a lane | `handlers/tenantlanemoves` (`Store`) |
| Move a tenant to another storage location; confirm cleanup (re-auth) | `handlers/tenantstoragemoves` (`Store`, `Show`, `Update`) |

Permissions: `roles-and-permissions.md` §3.

#### 4.3 How data reaches the console

- **Workers push aggregates**: the `tenancy.Job` middleware adds each attempt's outcome and duration to a per-process buffer in a Core service, `QueueMetrics` (mutex-protected, `services.md#shared-state-and-concurrency`). When the buffer is older than 60 s, the next finishing job flushes it with one upsert (`... on conflict do update set succeeded = succeeded + excluded.succeeded, ...`) on the `central` connection, plus the lane heartbeat. A crash loses at most one minute of metrics. The framework documents no metrics exporter (ADR-0006 D4), so this is the console's source; OTEL traces keep the detail.
- **Aggregates only:** counts and durations, keyed by tenant, module and lane. No payloads, no record IDs, no personal data.
- **No cross-tenant leak to tenants:** tenants read only their own rows, through a Core contract that uses `tenancy.FromContext(ctx)` (ADR-0008 §3.4).

#### 4.4 What the tenant back office shows

A "Usage" page (`app.<domain>/t/{tenant}/usage`, `core.usage` permission): storage used against quota, file count, maximum file size and allowed types, and, for long operations such as imports, "your background work is queued and will take longer". Not shown: lanes, breakers by name, other tenants or platform totals. What exactly the tenant sees at a limit or while a breaker is open is Q50.

### 5. Failure isolation matrix

| # | Failure | Blast radius | Detection | Mitigation |
|---|---|---|---|---|
| 1 | One tenant's database down or unreachable | That tenant only: requests get the neutral `503` (ADR-0008 §3.1); its jobs wait | `database_unavailable` results; `Acquire` errors in metrics | `database` breaker opens after 3 errors; jobs release without connections or slots; new jobs spill to `-low`; half-open probe; alert. Other tenants' jobs keep their slots (F-001 AC-23.6). |
| 2 | One tenant's jobs crash in a loop (bad data, poison payload) | That tenant and module | Failure ratio per tenant and module | Breaker for that scope; `MaxErrors` ends each job; failures indexed and quarantined; operator fixes then retries per tenant |
| 3 | One tenant floods dispatch | That tenant's latency only; its critical work keeps running | Spill and delay counts; noisy-tenants list | Soft backlog spills to `-low`; hard backlog delays bulk work; concurrency slots and rate limits at execution; `core-high`/`core` never see tenant work (§2.1); operator moves the tenant to a pooled or dedicated lane (COR-33) |
| 4 | One tenant's jobs are slow (long, not failing) | That tenant's throughput | Duration p95 and max per tenant | Slots cap how many workers it can hold; profile timeout; `statement_timeout` on its role |
| 5 | One tenant over its storage quota | That tenant's new uploads | Quota blocks; 80 % and 100 % warnings | New uploads blocked, reads never blocked, nothing deleted, deletes still work; critical files still written (Q51, §3.3) |
| 6 | A dedicated bucket down or throttled | That tenant's file operations | Storage call errors; location `degraded` | Fail fast per location; jobs retry; other tenants are on other buckets; the tenant can be moved back to a shared location (§3.6) |
| 7 | A dedicated worker lane down | That lane's tenants' background work (their web keeps working) | Heartbeat older than 5 minutes; oldest-job age on the lane | Alert; restart the deployment; or switch the tenant back to the shared lane (§2.5) so new jobs flow while old ones wait for the lane |
| 8 | A shared module lane overloaded | Every shared tenant of that module, as latency | Depth and oldest-job age per queue | Autoscaling on depth (§7); per-tenant caps keep one tenant from causing it; `worker-<module>-low` keeps spilled work moving |
| 9 | **Shared queue backend down** (SQS or Cloud managed queues; *superseded by ADR-0010 (NATS JetStream), 2026-12-03.*) | **All tenants'** background work; requests that dispatch | Dispatch errors | SQS is a multi-AZ regional service. A dispatch that fails after a commit leaves the data committed and the error reported (`queues.md#jobs-and-database-transactions`): the reconciliation sweeps (`domain-model.md` §9) re-dispatch the money-critical work; an outbox is the next step. Redis as the queue backend is not recommended because a failover can lose acknowledged jobs and a flood can exhaust its memory. |
| 10 | **Central database down** | **All tenants** partially: registry and profile reads after caches expire, dispatch admission (fails open on cached profiles), failed-job recording, workflow store, console | Health checks | Managed HA Postgres with a standby and PITR (ADR-0006 §9); profile, registry and breaker caches keep serving recent values; metrics flush drops a minute; workflows resume after recovery (`workflow:recover`, `workflows.md#commands`). An honest single point of failure, as in ADR-0007 and ADR-0008. |
| 11 | **Redis or Valkey down** (cache, locks, rate limits) | All tenants: sessions and cache (ADR-0006), and the fairness layer | Store errors | Managed Valkey with a replica and automatic failover. The fairness layer **fails open**: without the store, jobs run without slots, rate limits and breakers, and a warning is logged, because availability matters more than fairness for a short outage. Isolation of data does not depend on it. |
| 12 | **Shared bucket outage** | All tenants on that location: uploads and private downloads; public files keep serving from the CDN cache | Storage errors on the location | S3 regional availability; versioning and cross-region replication for disaster recovery; the location is marked `degraded` so calls fail fast |
| 13 | A whole tenant database cluster down | Every tenant on that cluster (ADR-0008 §7.3) | Many `database` breakers at once | Per-tenant breakers contain worker load; cluster failover per ADR-0006 §9; the module-incident rule (§2.4) raises one alert |
| 14 | A module bug that fails for every tenant | That module, all tenants | More than 20 % of active tenants trip | One platform alert; `queue:pause` on the module queues; rollback |
| 15 | Scheduler down | Every tenant's scheduled work, delayed | Missing fan-out metrics | Single runner restarted by the platform; sweeps catch up because each per-tenant job applies all overdue work (`state-machines.md` §0) |

### 6. Per-plan configuration (illustrative only)

**Every number below is an illustrative default for load testing and discussion. The real tiers, names and numbers are product decisions (Q47, with Q29).**

| Setting | Starter | Growth | Enterprise |
|---|---|---|---|
| Queue lane | shared | shared | shared; a dedicated lane by operator decision (Q49) |
| Jobs running at once, per module / total (plus 2 critical slots) | 2 / 4 | 4 / 8 | 8 / 16 (more on a dedicated lane and cluster) |
| Job starts per minute, per module | 120 | 600 | 3,000 |
| Soft backlog (spill) / hard backlog (bulk delayed), per module | 500 / 5,000 | 2,000 / 20,000 | 10,000 / 100,000 |
| Maximum job time | 2 min | 5 min | 15 min |
| Maximum `RetryFor` / `MaxErrors` | 6 h / 3 | 24 h / 5 | 72 h / 5 |
| Unfinished workflow runs | 50 | 200 | 1,000 |
| Breaker: failures in 5 min and failure ratio | 20 and 50 % | 20 and 50 % | 50 and 50 % |
| Storage location | shared | shared | shared regional, or a dedicated bucket (COR-34) |
| Storage warnings / block | 80 % and 100 % / new uploads at 100 % | same | same (Q51) |
| Storage quota / objects | 5 GB / 50,000 | 50 GB / 500,000 | 500 GB+ / by contract |
| Largest file | 20 MB | 100 MB | 1 GB |
| Allowed types | image, document | + audio, archive | by contract |
| Storage writes per minute | 60 | 300 | 1,500 |
| Tenant schedules / shortest interval | 10 / 15 min | 50 / 5 min | 500 / 1 min |
| Database statement timeout | 15 s | 30 s | 60 s |

### 7. Deployment

| Role (additions to ADR-0006 §1) | Command | Scales on |
|---|---|---|
| `worker-core` (changed) | `./app queue:work --queue=core-high,core --concurrency=N`: control-plane jobs only | Depth; never shares capacity with tenant work |
| `worker-core-tenant` (new) | `./app queue:work --queue=core-tenant-high,core-tenant,core-tenant-low --concurrency=N`: tenant mail, notifications, timeline | Depth and oldest-job age |
| `worker-<module>` (shared lane) | `./app queue:work --queue=<module>-high,<module>,<module>-low --concurrency=N` | Depth and oldest-job age of the three queues |
| `worker-<module>-low` | `./app queue:work --queue=<module>-low --concurrency=2` | Not scaled; 1 replica, so spilled work always moves |
| `worker-lane-<L>` (pooled or dedicated) | `./app queue:work --queue=<all queues of lane L, high first> --concurrency=N`, env `APP_LANE=<L>` | Depth of the lane's queues; can scale to zero when idle |

- **Phase 1, Laravel Cloud.** One shared lane on the managed queues (`QUEUE_CONNECTION=cloud`), with Cloud's autoscaling (`queues.md#running-workers-on-laravel-cloud`). *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.* **Per-queue worker pools on Cloud are unverified (ADR-0006 D2).** The split `worker-core` / `worker-core-tenant`, the `-low` deployments and dedicated lanes all depend on them (B12). If Cloud offers one worker pool only, that pool runs `--queue=core-high,core,core-tenant-high,<module>-high,…,core-tenant,<module>,…,<module>-low` in that priority order: control-plane and critical (`-high`) work still comes first, which keeps D24 rules 2 and 3 true, at the cost of less isolation between modules. Per-tenant retry and forget depend on B13. If either fails, Phase 1 keeps one shared lane with all per-tenant caps, and dedicated lanes wait for Phase 2.
- **Phase 2, Kubernetes.** **Recommended production backend: Amazon SQS standard queues** (`QUEUE_CONNECTION=sqs`, `queues.md#amazon-sqs`), created by infrastructure-as-code with the lanes. One `Deployment` per lane and per shared module. KEDA's SQS scaler on each queue's depth (an AWS feature, not the framework; the metrics-API fallback of ADR-0006 D3 stays). Failed jobs land in the central `failed_jobs` table, so the console can retry and forget per tenant. *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.*
- **Why not Redis or the database as the production queue backend:** Redis loses acknowledged jobs on an asynchronous failover unless run with persistence and care, keeps the backlog in memory (a flooding tenant becomes a memory problem for everyone), and its key layout is undocumented (D3). The `database` driver puts every dispatch and reservation on the central database, which is already the most shared component.
- **Creating a dedicated lane:** an infrastructure-as-code change (queues, deployment, scaler) reviewed like code, then registration in the console. Minutes to an hour, not seconds. That is deliberate: lanes cost money and are sold by contract.
- **Cost:**
  - Shared lanes: no change from ADR-0006.
  - Each dedicated lane: a floor of one replica unless scaled to zero (a cold start of seconds to a minute for the first job), plus three SQS queues per module (cost per request, negligible when idle).
  - Each dedicated bucket: small storage overhead, plus infrastructure-as-code and runbook work.
  - Central database: metrics rows (about 200 tenants × 7 modules × 288 buckets a day at most, 14-day retention) and the failed-job index; well within the central database's size, but counted in its sizing.
  - Price dedicated lanes and buckets into Enterprise plans.

## Options considered

### Queue isolation

#### Option Q1: Shared module queues with per-tenant caps, spill-over, breakers, and optional dedicated lanes (chosen)
| Dimension | Assessment |
|---|---|
| Complexity | Medium: a dispatcher, an extended middleware, a few central tables. All on documented primitives (job middleware, `rate.Attempt`, cache locks and counters, `OnQueue`). |
| Cost | Low for the shared case; dedicated capacity only where paid for |
| Scalability | Per module and per lane, as ADR-0006 |
| Isolation | Bounded share per tenant; full isolation of capacity on dedicated lanes. Not strict fairness: released jobs cost reservations. |

#### Option Q2: One queue per tenant and module for every tenant (`commerce-t<id>`)
A worker serves only the queues listed at start, in priority order (`queues.md#worker-options`). Hundreds or thousands of queues per module would need workers that poll them all, and SQS queues created per tenant at provisioning. **Rejected** as the default; kept for dedicated lanes only, where a lane has a small, fixed queue list.

#### Option Q3: SQS FIFO with a message group per tenant
Gives per-tenant ordering and spreads delivery across groups, but processes one job at a time per group and cannot delay jobs (`queues.md#fifo-queues`). Timers and backoff need delays. **Rejected** for module queues.

#### Option Q4: A custom fair-queue driver (`queue.Driver`)
A driver with per-tenant sub-queues and weighted round-robin would give real fairness without releases (`queues.md#writing-a-driver`). It is new infrastructure code to run and prove (`queuetest.TestDriver`) on a beta framework. **Deferred**: revisit if release churn (§2.3) shows in load tests.

#### Option Q5: A deployment per tenant
The old "single-tenant per client" model (ADR-0004 Option A). **Rejected.**

### File storage

| Option | Assessment | Decision |
|---|---|---|
| S1: Shared bucket per region with prefix `tenants/{id}/`, Core files service, quotas | Cheap, simple, consistent with ADR-0006 and F-001 AC-9.x. Isolation is application-enforced. | **Chosen** as the default |
| S2: A bucket per tenant for everyone | Strong separation, but account bucket quotas, a configured disk and an infrastructure change per tenant, and a deploy for each new tenant (B16) | **Rejected** as default; offered as a dedicated location |
| S3: Per-tenant IAM through STS session policies on the prefix | Enforcement below the application, like ADR-0008's database roles. Needs STS calls and credential caching that the framework does not document. | **Deferred**: revisit when a contract or audit requires it |
| S4: Client-owned bucket (BYO) | Shared responsibility for purge, backup and availability | **Out of scope** (COR-35, Later; Q48) |

### Queue backend for production

| Backend | Failed jobs in `failed_jobs` | HA and durability | Fit |
|---|---|---|---|
| `cloud` (managed, SQS-backed) | No, Cloud dashboard | High | Good in Phase 1, minus per-tenant retry (B13) and lanes (B12). *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.* |
| `sqs` | Yes | High (multi-AZ) | **Recommended** for production with lanes. *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.* |
| `redis` | Yes | Depends on setup; failover can lose jobs | Not recommended |
| `database` | Yes | Central database load | Local and CI only |

## Trade-off analysis

- **Fairness vs simplicity.** Strict fair scheduling needs a custom driver (Q4). Caps plus spill-over plus breakers give a **bounded** share per tenant with documented primitives. The price is wasted reservations when a tenant is over its cap, which the soft backlog bounds.
- **Approximate vs exact counters.** Backlog counts are approximate and fail open. Exact per-tenant counts would need a per-tenant queue (Q2) or a custom driver. A fairness cap that is occasionally loose is acceptable; correctness never depends on it.
- **Availability vs fairness when Redis fails.** The fairness layer fails open. The alternative, stopping all jobs when Redis is down, would turn a cache outage into a platform outage.
- **Application-enforced storage isolation.** Cheaper and simpler than per-tenant buckets or STS, but weaker than ADR-0008's database roles. The guard, the single files service, and the framework's path checks are the controls.
- **Deploy-level lanes and buckets vs runtime creation.** Requiring infrastructure-as-code slows dedicated capacity to minutes or an hour, but keeps infrastructure reviewable, costed and out of the console's credentials.

## Consequences

- Positive:
  - One tenant cannot hold more than its slots in any module, cannot fill a module queue beyond its soft backlog, and its failures and database outages stop consuming workers within one breaker window.
  - Operators see, per tenant, backlog, failures, breaker state, lane, storage against quota and database state, and can act on one tenant only.
  - Plans configure infrastructure limits; per-tenant exceptions are audited and can expire.
  - Storage isolation becomes one service with a guard, plus quotas and metering for COR-09 and COR-26.
  - Dedicated capacity (lanes, buckets) is available for Enterprise without changing module code.
- Negative / technical debt:
  - More hand-built plumbing on a beta framework (dispatcher, middleware, breaker, failed-job index, files service). Re-verify on every framework upgrade.
  - Release churn and approximate counters need load testing and tuning.
  - Every tenant job must use `RetryFor` and `MaxErrors`; the guard enforces it.
  - Storage isolation inside a shared bucket is application-enforced.
  - New central tables add write load (metrics, failed-job index) to the central database.
  - Lanes and buckets add infrastructure-as-code and runbooks.
- To revisit:
  - A custom fair-queue driver if release churn shows (Q4).
  - STS-scoped per-tenant storage credentials if an audit asks (S3).
  - Moving metrics to Prometheus or OTEL metrics in Phase 2 (ADR-0006 D4), keeping only daily totals in central.

## Risks

| Risk | Mitigation |
|---|---|
| A module dispatches with `queue.Dispatch` or uses `storage` directly, bypassing limits and prefixes | Guards in `tests/architecture`; checklist bullets in `AGENTS.md`; review |
| A tenant job uses `Tries` only, and releases fail it early | Job registry guard checks `RetryFor` and `MaxErrors` |
| Release churn wastes worker capacity | Soft backlog bound, jittered release, load tests; Q4 as the fallback |
| Slot locks leak after a crash | Lock TTL = profile timeout + 30 s; the middleware's own deadline keeps the job shorter than the TTL |
| Approximate counters drift | Expiry after an hour; fail-open; console marks them as approximate |
| Breakers trip for everyone on a platform bug | Module-incident rule (§2.4); alert once; operators pause the module |
| Personal data in job errors shown to operators | The console shows reason codes only, never payloads or error texts (D21); checklist bullet; review |
| A module marks heavy work as critical, bypassing every cap | Critical class declared on the type; the guard lists critical types for review; critical jobs have only 2 reserved slots per tenant |
| A retried money or access job repeats a side effect | Compare-and-set transitions and dedupe keys (`state-machines.md` §0); `IdempotentRetry` required by the guard; bulk retry skips the others |
| Tenant mail floods the control-plane queue | `core-high`/`core` hold control-plane jobs only; tenant Core work on `core-tenant*` with tenant limits (§2.1) |
| Operator override gives one tenant too much | Platform ceilings; reason and audit required; expiry |
| Dedicated lane down unnoticed | Heartbeat check and alert; switch back to the shared lane |
| Storage counter and ledger diverge | Atomic reservations; nightly recount; orphan sweep |
| Central database load grows with metrics | 5-minute buckets, 14-day retention, one upsert per process per minute |

## Verification items (not documented by the framework)

Numbering continues ADR-0008's B1 to B11.

| # | Item | Proposed fallback |
|---|---|---|
| B12 | Laravel Cloud runs separate worker clusters, each with its own `--queue` list (lanes and `worker-<module>-low`), scales each on its own queues, and accepts lane queue names without manual setup; and whether Cloud workers can use an `sqs` connection to our own AWS queues with autoscaling (extends ADR-0006 D2) | Phase 1 with one shared lane and per-tenant caps only; dedicated lanes from Phase 2 (Kubernetes, KEDA, SQS) |
| B13 | With `QUEUE_CONNECTION=cloud`, failed jobs live in the Cloud dashboard (`queues.md#laravel-cloud`): whether Cloud offers an API to retry or delete one failed job from our console | Our index still lists failures per tenant; retry and forget happen in the Cloud dashboard until the move to `sqs` |
| B14 | Whether the `sqs` and `cloud` drivers implement `queue.Sizer` (`Sizes` returns `ok = true`) | Queue depth from CloudWatch (`ApproximateNumberOfMessages*`) and KEDA's SQS scaler; lane retirement checks CloudWatch |
| B15 | That a `queue.Release` returned by middleware before `Handle` (and the rate-limit release) does not count toward `MaxErrors` (the docs say releases count toward `Tries` and that `MaxErrors` counts "failed attempts") | Raise `MaxErrors` for tenant jobs and rely on the breaker and `RetryFor` |
| B16 | `filesystem.md#on-demand-disks` says built S3 disks generate temporary URLs; `go doc storage Disk.Build` says built disks do not support `URL` or `TemporaryURL` | Locations are configured disks (chosen design). If built disks do support URLs, dedicated buckets can be added at runtime from the registry without a rollout. |
| B17 | `TemporaryUploadURL` returns only URL, method and headers: whether a maximum size or a `Content-Length` can be signed | The staging prefix plus confirm step of §3.3 (chosen design) |
| B18 | Timeouts and retries of S3 calls (throttling `503 SlowDown`) are not documented | Per-call context deadlines and the location `degraded` flag (§3.1) |
| B19 | Routing queued listeners to the tenant's lane through `JobOptions()` (which receives the job but no `ctx`) from a process snapshot of lane assignments | Queued listeners stay on the shared lane (chosen); heavy work re-dispatches through `tenancy.Dispatch` |
| B20 | Laravel Cloud Object Storage: versioning, lifecycle rules by prefix, cross-region replication, bucket policies, CDN in front | Use Amazon S3 (or another S3-compatible store with these features) through `config.S3Disk` for tenant files |
| B21 | `ALTER ROLE t_<id>_app SET statement_timeout` by the `CREATEROLE` provisioner on the chosen provider; per-database `pool_size` in PgBouncer with `auth_query` for tenants with higher job concurrency | A cluster-wide `statement_timeout` default on all tenant roles; tenants needing more concurrency go to a dedicated cluster (ADR-0008 §7.3) |
| (kept) | ADR-0006 D2, D3, D4; ADR-0008 B4, B8, B10 | As in those ADRs |

## Action items

1. [ ] Product owner: approve or change this ADR (D24), and answer Q47 to Q51. *ADR accepted by the product owner on 2026-12-03; the production queue backend was decided the same day (ADR-0010); Q47 to Q51 and the other further points are still open.*
2. [ ] F-001 architecture (if the business analyst agrees, see "Impact on F-001"): introduce `tenancy.Dispatch` and `tenancy.StartWorkflow` as the only dispatch path (without limits yet), the files service with the `tenants/{id}/` prefix, and the two new guards, so that later limits change no module code. *Dispatcher part designed in F-001a (architecture D-17, §2.2 delivery note); the files service and the storage guard remain for F-001b.*
3. [ ] COR-28 architecture (MVP): `core_plan_infra`, `core_tenant_infra`, `TenantProfiles`, resolution, caching, audit, platform ceilings, the profile view in the console.
4. [ ] COR-29 architecture (MVP): the Core dispatcher, job classes and the critical list (after Q50), the full `tenancy.Job` sequence, breakers, spill-over, the `core` / `core-tenant` split, `core_tenant_queue_states`, pause and resume. Resolve B12 (Cloud worker pools), B15, B19, B21.
5. [ ] COR-30 architecture (MVP): the files service, `core_storage_locations` (shared ones only), `core_tenant_storage`, reservations, the overage policy (after Q51), reconciliation, storage meters, the tenant usage page. Resolve B17, B18, B20.
6. [ ] COR-31 architecture (R2): `core_failed_jobs`, reason codes, `IdempotentRetry`, per-tenant retry, forget and flush. Resolve B13.
7. [ ] COR-32 architecture (R2): `QueueMetrics`, `core_tenant_queue_metrics`, lane and queue views, the noisy-tenants list, alerts. Resolve B14.
8. [ ] COR-33 and COR-34 architecture (R3): lanes and their moves, dedicated storage locations, `MoveTenantStorage`. Resolve B16.
9. [ ] Spike before COR-29: load test release churn and the slot scheme with one flooding tenant and 50 normal tenants, and check that critical jobs keep their latency.
10. [ ] Infrastructure-as-code modules for a lane (queues, deployment, scaler) and a storage location (bucket, policy, lifecycle, replication).
11. [ ] Runbooks: tenant breaker tripped, lane down, lane move, storage move, storage restore for one tenant, module-wide incident.
12. [ ] Guards in `tests/architecture`: no `queue.Dispatch`, `queue.Bulk`, `queue.OnQueue`, `queue.NewChain`, `queue.NewBatch`, `workflow.Start`, `workflow.StartOnce`, `workflow.OnQueue` under `modules/` (use the Core dispatcher); no `go.laravel.com/storage` import under `modules/`; tenant jobs return `RetryFor > 0` and `MaxErrors > 0`; critical jobs and money or access jobs declare `IdempotentRetry`; no tenant-triggered job type defaults to `core-high` or `core`; the list of critical types is printed for review.
13. [x] Bullets for the "Developer checklist for multi-tenant, modular code" in `AGENTS.md` (done: applied on 2026-12-03, when this ADR was accepted; `AGENTS.md` holds the applied text, which defers `TenantJobClass` and `IdempotentRetry` until COR-29 ships them):
    - "Dispatch tenant jobs, chains, batches and workflow starts only through the Core dispatcher (`tenancy.Dispatch`, `tenancy.StartWorkflow`), never with `queue.Dispatch` or `workflow.Start`. Tenant jobs set `RetryFor` and `MaxErrors`, because tenant limits delay jobs by releasing them. Mark bulk work (imports, re-indexing, mass mail) with `TenantJobClass`; mark a job critical only if it is on the approved critical list."
    - "Make every tenant job safe to retry. Jobs that touch orders, payments, refunds or enrollments use compare-and-set transitions and dedupe keys, and declare `IdempotentRetry`."
    - "Read and write tenant files only through the Core files service. Never import `go.laravel.com/storage` or name a disk in module code."
    - "Never put personal data in job errors or workflow attributes."
14. [ ] Product manager: keep D24, COR-28 to COR-35 and Q47 to Q51 in line with this ADR once it is decided (see "Impact on F-001 and the catalogue").

## Open questions for the product owner

The catalogue holds them; this ADR's recommendations:

| # | Question | Recommendation in this ADR |
|---|---|---|
| Q47 | Plan tiers and their numbers | §6 is illustrative only. Decide names and numbers with Q29, and whether infrastructure limits are sold inside plans or as add-ons. |
| Q48 | Client-owned (BYO) bucket | Not until an enterprise contract needs it (COR-35, §3.7) |
| Q49 | Dedicated lanes: operator tool or plan feature? | Operator tool first (§2.5). No plan column until decided. |
| Q50 | What the tenant sees at a limit or an open breaker, and which work may never be paused | Tenant sees "queued, will take longer", never an internal state name. The default critical list is in §2.4: payment results, fulfilment after payment (enrollment and attempt grants), refunds in progress, stock and attempt timers, the paid-order receipt, password reset and verification mail. |
| Q51 | Quota overage policy | Warn at 80 % and 100 %, block new uploads at 100 %, never block reads, never delete (§3.3). Critical files (invoices, receipts) are still written. |

Further points for the product owner, not yet in the catalogue (still open after the ADR's acceptance on 2026-12-03; the ADR's recommendation applies until they are answered):
1. **Production queue backend:** SQS on our own AWS account in Phase 2 (proposed), Cloud managed queues in Phase 1 with the per-tenant retry limit of B13. **Decided:** superseded by ADR-0010 (NATS JetStream), 2026-12-03.
2. **The `core` / `core-tenant` split** (§2.1), an amendment to ADR-0006 §1 that adds one worker role.
3. **Data residency for files (Q31):** regional shared locations matching the tenant's database region (proposed).
4. **Failed-job retention:** 14 days (proposed).

## Impact on F-001 and the catalogue

**F-001 (COR-01).** No requirement contradicts this ADR. F-001 keeps noisy neighbours out of scope. Points for the business analyst:
- AC-6.2 (dispatch without a tenant fails) is naturally met by the Core dispatcher. COR-29 (MVP) needs the dispatcher anyway; introducing `tenancy.Dispatch` in F-001, even without limits, avoids touching every module later. This is a small scope addition for F-001a or F-001b, to decide with the analyst. *Decided 2026-12-03: F-001a ships the dispatcher without limits (F-001 architecture D-17, §2.2 delivery note).*
- AC-9.1 to AC-9.4 (files) are met by the Core files service (§3.1), in F-001b, which COR-30 then extends with quotas. Dedicated buckets keep the `tenants/{id}/` prefix, so AC-9.2 stays true.
- AC-23.6 (a tenant's database unreachable, other tenants keep running) is strengthened by the `database` breaker; F-001 needs only the release behaviour of ADR-0008.
- Two new guards (dispatcher, storage) would join the F-001 guard set if the analyst accepts the first point. *The dispatcher guard is in F-001a; the storage guard remains for F-001b.*

**Catalogue (owned by the product manager; this ADR does not edit it).**

| Item | Sections of this ADR |
|---|---|
| D24 | Ground rules in the header; the whole ADR |
| COR-28 Tenant infrastructure profile and plan limits (MVP) | §1, §6 |
| COR-29 Per-tenant queue fairness, limits and circuit breaker (MVP) | §2.1 to §2.4, §2.6, §2.8, §5 |
| COR-30 Per-tenant storage on a prefix, with quota and metering (MVP) | §3.1 to §3.5 |
| COR-31 Failed jobs per tenant in the console (R2) | §2.7, §4.2 |
| COR-32 Queue and worker monitoring (R2) | §4.1, §4.3 |
| COR-33 Dedicated worker lane, including moves (R3) | §2.5, §7 |
| COR-34 Dedicated bucket, including moves (R3) | §3.6 |
| COR-35 Client-owned bucket (Later) | §3.7 |
| COR-14 (fair use) | Its background-work and storage-rate parts are now COR-29 and COR-30; HTTP and sign-in limits stay in COR-14 |
| COR-09, COR-26 | Storage quota and meters `storage_bytes`, `storage_objects`, `jobs_processed`, `jobs_failed` |
| COR-03, COR-20 | The console tab and the noisy-tenants list |
| COR-15, COR-16 | Export and purge per prefix or bucket (§3.4) |
| COR-23 | Database placement only; lanes and buckets are COR-33 and COR-34 |
