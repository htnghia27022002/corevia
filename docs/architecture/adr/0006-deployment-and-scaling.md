# ADR-0006: Production deployment and per-module scaling

- Status: accepted
- Date: 2026-12-03
- Deciders: product owner (decisions approved 2026-12-03), tech lead
- Related: ADR-0001 (stack), ADR-0004 (tenancy), ADR-0005 (modules), ADR-0008 (central database and one database per tenant)
- Amended by ADR-0008 (2026-12-03): the database is one central database plus one database per tenant, spread over one or more Postgres clusters. The migrate step, the connection budget, the pooler, backups, secrets and environments change accordingly. The affected sections say so inline. Mentions of silo databases below are superseded.
- **Amended by [ADR-0009](0009-per-tenant-workers-queues-and-storage.md) (accepted 2026-12-03).** First recorded here as a proposed amendment on 2026-12-03. This note is authoritative where the sections below differ. The production queue backend has since been decided by the product owner (NATS JetStream, ADR-0010, 2026-12-03). The `core` / `core-tenant` split stays open with the product owner as an ADR-0009 "further point"; until it is answered, ADR-0009's recommendation applies:
  - §1: each module gets a third queue, `<module>-low` (spill-over), served by `worker-<module>` after `-high` and the main queue, plus a one-replica `worker-<module>-low`. `worker-core` serves control-plane jobs only (`core-high,core`); tenant-triggered Core work (mail, notifications, timeline) moves to `core-tenant-high,core-tenant,core-tenant-low` on a new `worker-core-tenant` role. Pooled and dedicated **lanes** add `worker-lane-<L>` deployments serving `<module>[-high|-low]-<L>` queues, created by infrastructure-as-code (ADR-0009 §2.1, §2.5, §7).
  - §3 "Queues": the recommended production backend becomes **Amazon SQS standard queues** (`sqs`) in Phase 2, not Redis, so that failed jobs land in the central `failed_jobs` table and the console can retry them per tenant. Phase 1 keeps `cloud` with the limits of ADR-0009 B12 and B13. *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.*
  - §3 connection budget: per-tenant concurrency slots bound the worker load on each tenant database (ADR-0009 §2.6).
  - §3 "Files": tenant files only through the Core files service, on configured disks per storage location (ADR-0009 §3).

## Context

The platform is multi-tenant (ADR-0004) and modular (ADR-0005). Load is uneven across modules and over time:
- storefront traffic follows tenants' marketing campaigns;
- the back office is steady;
- Assessment spikes during exam windows;
- TMS (later) ingests a constant stream of vehicle tracking points.

Scaling the whole application for one hot module wastes money, and one module's backlog must not delay another module's jobs.

The application compiles to **one binary** (`deployment.md#building-for-production`). The same binary serves HTTP (`./app`), runs workers (`./app queue:work`), runs the scheduler (`./app schedule:run`) and runs migrations (`./app migrate --force`). Laravel Cloud is the documented first-class host. The team wants a path to Kubernetes that does not need a rewrite.

## Decision

### 1. One binary, several process roles

| Role | Command | Receives | Scales on | Notes |
|---|---|---|---|---|
| `web-storefront` | `./app` | Tenant subdomains and custom domains | CPU and requests per second (p95 latency guard) | Public, cacheable, spiky |
| `web-backoffice` | `./app` | `app.<domain>`, `admin.<domain>` | CPU and requests per second | Staff traffic, steadier |
| `api` | `./app` | `api.<domain>`, and `ingest.<domain>` as its own deployment of this role when hot (see §5) | Requests per second | Stateless, `api` route group |
| `worker-core` | `./app queue:work --queue=core-high,core --concurrency=N` | — | Queue depth and oldest-job age | Mail, notifications, audit, timeline |
| `worker-<module>` | `./app queue:work --queue=<module>-high,<module> --concurrency=N` | — | Queue depth and oldest-job age | One per module: `commerce`, `cms`, `learning`, `assessment` (later `crm`, `tms`, `ticketing`) |
| `worker-broadcasts` | `./app queue:work --queue=broadcasts` | — | Queue depth | `BROADCAST_QUEUE=broadcasts` (`broadcasting.md#configuration`) |
| `scheduler` | `./app schedule:run` every minute | — | Not scaled: a single runner | Every task uses `OnOneRunner` (`scheduling.md#running-on-one-runner`), with a shared cache store |
| `reverb` | Managed Reverb (Phase 1), see §6 | WebSocket clients | Connections | `reverb:start` is local only (`websockets.md#production`) |
| migrate (a step, not a role) | `./app migrate --force` (central), then `./app tenants:migrate --cohort=canary --force` and `./app tenants:migrate --cohort=rest --force` (ADR-0008 §5.4) | — | — | Runs once per deploy (`deployment.md#running-migrations`) |

Facts from the docs:
- `queue:work` takes a connection and `--queue` with queues in priority order, plus `--concurrency`, `--max-jobs` and `--max-time` (`queues.md#worker-options`). That is all a module worker needs.
- Jobs pick their module's queue by default through `JobOptions(){ Queue: "<module>" }` (`queues.md`), and workflows through `WorkflowOptions(){ Queue: "<module>" }` (`workflows.md`).

**Every role registers every route, listener, job and workflow.** Roles differ only in the command they run, the traffic that the ingress sends to them, and their environment (`APP_ROLE`, `OTEL_SERVICE_NAME`, pool sizes). The design does this on purpose, for three reasons:
- workers must build URLs to routes (`urls.Route`) for mail links;
- the process that dispatches an event pushes its queued listeners, so every listener must be registered wherever events are dispatched (`events.md#queued-listeners`);
- the framework documents no way to serve only a subset of routes per process.

`APP_ROLE` is read once at startup through `env` in `configure` or in a package's `Register` (`configuration.md#reading-environment-variables`, `packages.md#configuration`). It turns on a small guard middleware, `middleware.ServeRole`. On a `web-*` or `api` process, the guard answers `404` to a host or path group that belongs to another role, so a misrouted ingress does not quietly serve the wrong surface. This guard is **design to verify** (D1). Its fallback is ingress routing alone.

### 2. Scaling one module alone

TMS tracking ingestion (a future module) as the worked example:

```
devices ──HTTPS──▶ ingest.<domain> ──▶ [api role, deployment "api-ingest", 2..40 replicas]
                                          handler validates + dispatches jobs.IngestPositions{TenantID,...}
                                          on queue "tms-high"  (no DB write in the request path)
                                                  │
                                                  ▼
                               [worker-tms, 1..50 replicas, --queue=tms-high,tms --concurrency=16]
                                          batch-inserts tms_positions (in each tenant's database)
```

- `api-ingest` is the same binary with `APP_ROLE=api`, deployed separately and placed behind its own hostname, so its autoscaler sees only ingestion traffic.
- `worker-tms` scales on the depth of `tms-high`. No other role changes.
- If `tms_positions` outgrows a tenant database, the next steps are partitioning by time inside that database and placing the tenant on a dedicated cluster (ADR-0008 §7.3). After that comes extraction (ADR-0005 §9).

The same pattern applies to Assessment exam windows: `worker-assessment` and `web-storefront` scale up, and the other roles stay as they are.

### 3. Infrastructure

| Concern | Choice | Grounding |
|---|---|---|
| Database | Managed PostgreSQL. **Central database**: the default connection (`DATABASE_URL`, read replicas through `DB_READ_HOSTS`, `DB_STICKY=true`, `DB_WRITE_URL`). **Tenant databases**: one per tenant, on one or more tenant clusters listed in `core_db_clusters`, opened at runtime with `db.Open` (ADR-0008 §2, §7.3). Tenant clusters may need a provider other than Cloud (ADR-0008 B8). | `database.md#read-and-write-connections`, `database.md#opening-databases-at-runtime` |
| Pooling | PgBouncer (or the provider's pooler) in **transaction mode** in front of every cluster. **Required** for tenant clusters (ADR-0008 §7.2), with `auth_query` for per-tenant roles, `min_pool_size = 0` and a small `default_pool_size`. | The application uses no session state. ADR-0004 V5 still covers prepared statements. |
| Cache, sessions, locks | Redis or Valkey: `CACHE_STORE=redis`, `SESSION_DRIVER=redis` | `cache.md#the-redis-store`, `session.md`. Managed Valkey on Cloud. |
| Queues | Phase 1: `QUEUE_CONNECTION=cloud` (managed, SQS-backed). Phase 2: `redis` (or `sqs`). *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.* | `queues.md#laravel-cloud`, `queues.md#drivers` |
| Files | S3-compatible object storage (Cloud Object Storage or an `s3` disk), private bucket plus a public bucket behind a CDN (`AWS_URL` = CDN domain), keys under `tenants/{id}/...` | `filesystem.md`, `deployment.md#what-goes-on-the-server` |
| Course video | A dedicated video provider (for example Mux, Cloudflare Stream or Bunny Stream; chosen in the Learning architecture), with signed playback. Upload and processing webhooks arrive on `Bare` routes (`routing.md#the-default-route-files`). | Never served from our object storage or our app |
| Observability | OpenTelemetry traces through `OTEL_EXPORTER_OTLP_*`, `OTEL_SERVICE_NAME=<app>-<role>`, `OTEL_RESOURCE_ATTRIBUTES=deployment.environment.name=<env>` | `tracing.md#exporting-traces` |
| Logs | JSON to stderr, with `tenant` and request ID on every line | `logging.md`, `context.md#adding-to-the-context` |
| Metrics | Phase 1: Cloud metrics. Phase 2: Prometheus. Queue depth from `queue.From(ctx).Sizes(...)`. | `queues.md#counting-jobs`. The framework documents no metrics exporter (D4). |

**Connection budget** (rewritten by ADR-0008 §7.1).
- Each process keeps up to `DB_MAX_CONNECTIONS` pooled connections (default 10) on the default (central) connection, `MaxConnections` on each named connection such as `central` (`database.md#defining-more-connections`), and up to `TENANT_POOLS_MAX` tenant pools of `TENANT_DB_MAX_CONNECTIONS` each (default 100 pools of 3), evicted when idle (ADR-0008 §2.2).
- When the request transaction is on (AC-3.7, ADR-0008 B6), every tenant request holds one tenant connection for its whole length. The budget is computed and checked in review for every scaling change:

```
per process  = DB_MAX_CONNECTIONS + MaxConnections(central)
             + min(TENANT_POOLS_MAX, active tenants) × TENANT_DB_MAX_CONNECTIONS
Σ over roles ( max_replicas(role) × per process(role) )  ≤ PgBouncer max_client_conn   (per cluster)
pool_size(central) + Σ active tenant databases on the cluster × default_pool_size
                                                          ≤ 0.8 × Postgres max_connections (per cluster)
```

Starting proposal (to tune with load tests):

| Role | Max replicas | Max connections |
|---|---|---|
| `web-storefront` | 20 | 20 |
| `web-backoffice` | 6 | 15 |
| `api` | 10 | 15 |
| each `worker-<module>` | 10 | concurrency + 2 |

For the central database that is about 900 client connections into PgBouncer, multiplexed onto about 100 to 150 server connections. For a tenant cluster at the F-001 target (200 tenant databases, 50 active, `default_pool_size = 2`), the server side is about 50 × 2 + 40 = 140 connections; the client side is bounded by `TENANT_POOLS_MAX` and idle eviction (worked example in ADR-0008 §7.1).

### 4. Phase 1: Laravel Cloud. Phase 2: Kubernetes.

**Phase 1, Laravel Cloud** (`deployment.md#deploying-to-laravel-cloud`). Cloud documents:
- autoscaling and scale-to-zero;
- preview environments for every pull request;
- managed Postgres and Valkey;
- managed queues that scale workers on depth, latency and throughput (`queues.md#running-workers-on-laravel-cloud`); as the production queue backend, superseded by ADR-0010 (NATS JetStream), 2026-12-03;
- a scheduler toggle;
- object storage, managed WebSockets (Reverb), and zero-downtime rollouts.

Settings:
- Build commands: `npm ci && npm run build`, then `go build -o app .`.
- Deploy commands: `./app migrate --force` (central), then `./app tenants:migrate --cohort=canary --force`, then `./app tenants:migrate --cohort=rest --force` (ADR-0008 §5.4). Cloud runs the deploy commands once per deploy. Whether a long tenant rollout fits in a deploy command is ADR-0008 B8; the fallback is a queued fan-out started by the deploy, gated per tenant by `schema_version`.
- Enable the Scheduler toggle on one cluster. When several instances run it, `OnOneRunner` with a shared `CACHE_STORE` keeps each task to one run.

**Phase 2, Kubernetes.**
- One `Deployment` per role, all using the same image (one tag per release).
- HPA on CPU and RPS for web and API.
- **KEDA** for workers. The scaler is either Redis list length or, to avoid depending on undocumented Redis key names, a metrics-API scaler on an internal endpoint that returns `queue.From(ctx).Sizes(...)` per queue (D3).
- The scheduler is a `Deployment` with one replica that runs `schedule:run` every minute, or a `CronJob`.
- Migrations run in a pre-deploy `Job`: central first, then the tenant rollout (ADR-0008 §5.4).
- Per-tenant logical backups run as a `CronJob` (ADR-0008 §6.4).
- Workers are restarted with `./app queue:restart` on rollout, or by the pod rollout itself (`queues.md#restarting-workers`).
- `terminationGracePeriodSeconds` is above `SERVER_SHUTDOWN_TIMEOUT` for web pods, and above twice the longest job `Timeout` for workers (`deployment.md#stopping-gracefully`, `queues.md#running-workers-in-production`).
- Readiness and liveness probes use `/up` (`deployment.md#health-checks`).
- `m.Proxies` lists the ingress CIDR (`middleware.md#trusting-proxies`).

**12-factor rules that keep the move portable:**
- All configuration comes from the environment.
- Processes are stateless: no local `storage/` for user data, sessions in Redis, files in S3.
- Logs go to stdout and stderr.
- One build artefact is promoted from staging to production.
- Backing services are attached by URL (`DATABASE_URL`, `REDIS_URL`, `AWS_*`, `OTEL_*`).
- Nothing in the code depends on Cloud. The `cloud` queue connection becomes `redis` with an env change. *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.*

### 5. Deployment diagram

```
                     DNS: *.platform.app, custom domains (CNAME → edge), app., api., ingest., admin.
                                              │
                                ┌─────────────▼──────────────┐
                                │ Edge / CDN + TLS (custom    │  static assets, public bucket
                                │ domains, WAF, rate limits)  │◀───────────── Object storage (S3)
                                └──┬──────────┬──────────┬───┘
                    tenant hosts   │ app./admin│    api.  │ ingest.
                                   ▼           ▼          ▼          ▼
                          ┌──────────────┐ ┌──────────┐ ┌──────┐ ┌────────────┐
                          │web-storefront│ │web-back- │ │ api  │ │ api-ingest │   (same binary,
                          │  2..20       │ │office 2..6│ │2..10 │ │  2..40     │    APP_ROLE=...)
                          └──────┬───────┘ └────┬─────┘ └──┬───┘ └─────┬──────┘
                                 │  dispatch jobs/events (per-module queues)   │
                                 ▼              ▼          ▼           ▼
          ┌──────────────────────────────── Queues (Cloud managed / Redis) ─────────────────────┐
          │ core │ commerce │ cms │ learning │ assessment │ broadcasts │ (tms) │ ...            │
          └──┬───────┬────────┬───────┬──────────┬────────────┬──────────┬─────────────────────┘
             ▼       ▼        ▼       ▼          ▼            ▼          ▼
        worker-  worker-   worker- worker-   worker-     worker-     worker-tms     scheduler (1, OnOneRunner)
        core     commerce  cms     learning  assessment  broadcasts                 │ fans out per-tenant jobs
             │       │        │       │          │            │                     │
             └───────┴────────┴───┬───┴──────────┴────────────┴─────────────────────┘
                                  ▼
                 ┌──────── PgBouncer (transaction mode) ────────┐        ┌─────────────┐
                 │  central cluster: central DB ──▶ replicas    │        │ Redis/Valkey│ cache, sessions,
                 │  (registry, identities, control plane)       │        │             │ locks, rate limits
                 │  tenant clusters 1..n: t_<id> per tenant     │        └─────────────┘
                 └──────────────────────────────────────────────┘
        Reverb (managed) ◀── broadcasts ──  browsers (Echo) subscribe t.{tenant}.* channels
        Video provider ◀── uploads/playback; webhooks ──▶ Bare routes on api
        OTLP collector ◀── traces from every role (OTEL_SERVICE_NAME=<app>-<role>)
```

### 6. Real-time (Reverb)

`reverb:start` "runs in a single process … and does not scale across multiple servers" (`websockets.md#production`).
- **Phase 1:** use Cloud's managed Reverb.
- **Phase 2:** keep a managed Reverb (or any Pusher-protocol service, `websockets.md#the-pusher-protocol`) rather than self-hosting `reverb:start` in Kubernetes. If we must self-host, run exactly one `reverb` replica and accept that it is a single point of failure (D5).

### 7. Environments

| Environment | Where | Data | Notes |
|---|---|---|---|
| local | `npm run dev` / `laravel dev` (server, worker, scheduler, Vite) | Central database plus one local database per demo tenant (2 demo tenants), created by the seed path of F-001 US-21. The local Postgres user needs `CREATEDB`. | `reverb:start` locally |
| CI | GitHub Actions + Postgres service | `RefreshDatabase` central test copies plus `tenancytest` tenant test databases (ADR-0008 §9.2). A separate job proves per-tenant role refusal. | `scripts/verify.sh` |
| preview (per PR) | Cloud preview environments | Fresh central database and demo tenant databases | Wildcard subdomain for tenant hosts (D6). Tenant databases need a cluster the preview can create databases on (ADR-0008 B8). |
| staging | Cloud (Phase 1) / cluster namespace (Phase 2) | Anonymised or synthetic data, at least two tenant clusters | Same roles as production, at minimum size |
| production | Cloud (Phase 1) / Kubernetes (Phase 2) | Live | Promotion of the artefact that passed staging |

### 8. Migration strategy

- Migrations are forward-only (`migrations.md`). Zero-downtime rollouts run the old and new binaries side by side, so every migration is **expand/contract**:
  - **Expand:** add nullable columns or columns with defaults, add new tables, and build indexes with `.Online()` in a `NoTransaction` migration (`schema.md#changing-large-tables`). Deploy code that writes both shapes.
  - **Backfill:** in batches, in a job or a `NoTransaction` migration.
  - **Contract:** drop the old columns in a later release, once no running binary reads them.
- Laravel holds a lock while migrating, so concurrent runs are safe (`deployment.md#running-migrations`). The tenant runner gets the same per-database advisory lock from `db.Migrator` (ADR-0008 §5.2).
- Order: central, then the canary tenants, then the rest (ADR-0008 §5.4). A central or canary failure stops the rollout before traffic shifts. A failure for one of the remaining tenants is isolated to that tenant, which answers `503` until it is fixed if the new binary needs the migration (`tenantmigrations.Required`, ADR-0008 §5.3).
- The central `migrate` runs as `central_migrator`; tenant migrations run as `tenant_migrator` (ADR-0008 §3.2). Neither credential is available to the runtime roles.
- `tenants:migrate-status` in a post-deploy check detects tenant drift, and `migrate:status` checks the central database.

### 9. Backups and disaster recovery (proposals to confirm)

| Target | Proposal | Mechanism |
|---|---|---|
| RPO, central database and each tenant cluster | ≤ 5 minutes | Managed PITR (continuous WAL archiving) per cluster |
| RTO, central database and each tenant cluster | ≤ 1 hour | Promote a replica, or PITR restore. `DB_WRITE_URL` points at the central writer endpoint; tenant clusters' endpoints are in `core_db_clusters`. |
| Per-tenant backup | Daily, kept 35 days (Q36) | `pg_dump -Fc` per tenant database to a private bucket, outside the app binary (ADR-0008 §6.4), or provider per-database snapshots |
| Per-tenant restore | ≤ 1 business day | Restore the dump or a PITR copy into a new database, migrate it, switch the registry (ADR-0008 §6.4) |
| Dedicated placement | Per contract | A dedicated or regional cluster (ADR-0008 §7.3) |
| Object storage | Versioning plus cross-region replication | Provider features |
| Redis | Not a source of truth | Cache and sessions can be lost. Queues on Cloud are SQS-backed. *Superseded by ADR-0010 (NATS JetStream), 2026-12-03.* |
| Drills | A quarterly restore test | Runbook |

### 10. Secrets management

- Phase 1 uses Cloud environment variables per environment. Phase 2 uses a cloud secret manager synced by External Secrets into Kubernetes `Secret`s. Nothing is committed: `.env` is ignored (`configuration.md`).
- `APP_KEY` is per environment, and Cloud generates it. Rotation uses `APP_PREVIOUS_KEYS` (`encryption.md`).
- The migrator credentials (`central_migrator`, `tenant_migrator`) are available only to the deploy step and the provisioning worker. The runtime gets the `app_central` URL and resolves tenant credentials itself.
- Tenant database credentials are never stored in columns. `core_tenant_databases.secret_ref` points at a derived password (`derived:v<n>`, from the versioned master key `TENANT_DB_SECRET_V<n>`) or a secret-manager entry (`sm:<path>`) (ADR-0008 §2.1). Cluster admin credentials (`tenant_provisioner`) are separate secrets referenced from `core_db_clusters`.
- Third-party keys (payments, video, mail) are read in `services.New` (`configuration.md#your-own-settings`) and are never logged. The query listener logs no bound values (`database.md#listening-for-queries`).

## Options considered

### Option A: One process type, scaled as a whole
**Pros:** simplest. **Cons:** a hot module scales everything, and one module's backlog delays all jobs. **Rejected.**

### Option B: Separate binaries per module
**Pros:** smaller images. **Cons:** contradicts ADR-0005 (one module). Listener registration and URL generation break across binaries. Several build pipelines. **Rejected.**

### Option C: One binary, roles selected by command and environment (chosen)
| Dimension | Assessment |
|---|---|
| Complexity | Low to medium: more deployments, one artefact |
| Cost | Pay only for the hot roles |
| Scalability | Per role and per module queue |
| Team familiarity | Uses only documented commands (`./app`, `queue:work --queue`, `schedule:run`, `migrate`) |

### Hosting: Cloud first vs Kubernetes first
Cloud covers autoscaling, managed queues, the scheduler, previews and zero-downtime deploys out of the box (`deployment.md`), so the team ships product instead of a platform. Kubernetes gives finer control: KEDA per queue, network policy, data residency regions, and cost at scale. The 12-factor rules keep the move a configuration change.

## Consequences

- Positive:
  - A hot module scales alone. Queues isolate module backlogs.
  - One artefact moves from preview to production.
  - Phase 1 needs almost no operations work.
- Negative / technical debt:
  - More deployments to watch. The connection budget must be recomputed for each scaling change.
  - Per-module worker scaling on Cloud is not documented (D2) and may need a Kubernetes-like workaround earlier than planned.
  - Custom-domain TLS and metrics need components outside the framework.

## Verification items (not documented by the framework)

| # | Item | Proposed fallback |
|---|---|---|
| D1 | One binary serves only a subset of routes per role. The framework documents no such feature, and routes must stay registered everywhere for `urls.Route` and listeners. Proposed: an `APP_ROLE` env read in `configure` or `Register`, with a `ServeRole` guard middleware. | Ingress and host routing only, with no in-app guard |
| D2 | Laravel Cloud can run separate worker clusters, each with its own `queue:work --queue=<module>` command, and scale each on its own queue depth. The docs describe managed queues that autoscale, but not per-queue clusters. | One managed worker pool for all queues, with priority ordering, until the move to Kubernetes |
| D3 | KEDA can read queue depth. The Redis key layout of the `redis` queue driver is not documented. | A KEDA metrics-API scaler on an internal endpoint that returns `queue.From(ctx).Sizes(...)` (`queues.md#counting-jobs`) |
| D4 | Metrics export: the framework documents traces only (`tracing.md`) | Cloud metrics. In Phase 2, an app endpoint for Prometheus, or OTEL metrics through our own instrumentation. |
| D5 | Self-hosted Reverb across several replicas is not supported (`websockets.md#production`) | Managed Reverb or a Pusher-protocol service. One replica as a last resort. |
| D6 | Cloud preview environments support wildcard tenant subdomains and custom domains | Path-based tenant selection in preview only (`/_t/{tenant}`), behind `APP_ENV != production` |
| D7 | The scheduler toggle on Cloud with several instances: is the cache shared? | `OnOneRunner` on every task, plus `CACHE_STORE=redis` (documented requirement) |

## Action items
1. [ ] Add the `APP_ROLE` and `OTEL_SERVICE_NAME` conventions and the queue names to `.env.example` in the first infrastructure feature.
2. [ ] Add `JobOptions`/`WorkflowOptions` queue defaults to the module template (ADR-0005).
3. [ ] Spike on Cloud: D2 (per-queue workers), D6 (wildcard domains in previews), ADR-0004 V4 (custom-domain TLS).
4. [ ] Load test before the first paying tenant: confirm the connection budget (with tenant pools) and the request-transaction overhead.
5. [ ] Write the runbooks: central and tenant restore, moving a tenant between clusters, a failed tenant rollout, failover, rotating `APP_KEY` and `TENANT_DB_SECRET_V<n>`.
6. [ ] Choose the tenant-cluster provider and pooler (ADR-0008 B8) before COR-05.
