# ADR-0006: Production deployment and per-module scaling

- Status: accepted
- Date: 2026-12-03
- Deciders: product owner (decisions approved 2026-12-03), tech lead
- Related: ADR-0001 (stack), ADR-0004 (tenancy), ADR-0005 (modules)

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
| migrate (a step, not a role) | `./app migrate --force` plus one run per silo connection | — | — | Runs once per deploy (`deployment.md#running-migrations`) |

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
                                          batch-inserts tms_positions (tenant_id-partitioned)
```

- `api-ingest` is the same binary with `APP_ROLE=api`, deployed separately and placed behind its own hostname, so its autoscaler sees only ingestion traffic.
- `worker-tms` scales on the depth of `tms-high`. No other role changes.
- If `tms_positions` outgrows the primary, the next step is partitioning by `tenant_id` or time. After that comes extraction (ADR-0005 §9).

The same pattern applies to Assessment exam windows: `worker-assessment` and `web-storefront` scale up, and the other roles stay as they are.

### 3. Infrastructure

| Concern | Choice | Grounding |
|---|---|---|
| Database | Managed PostgreSQL (primary + read replicas through `DB_READ_HOSTS`, `DB_STICKY=true`, `DB_WRITE_URL` for a failover writer endpoint) | `database.md#read-and-write-connections` |
| Pooling | PgBouncer (or the provider's pooler) in **transaction mode** in front of the primary | ADR-0004 requires `set_config(..., true)` only. V5 there covers prepared statements. |
| Cache, sessions, locks | Redis or Valkey: `CACHE_STORE=redis`, `SESSION_DRIVER=redis` | `cache.md#the-redis-store`, `session.md`. Managed Valkey on Cloud. |
| Queues | Phase 1: `QUEUE_CONNECTION=cloud` (managed, SQS-backed). Phase 2: `redis` (or `sqs`). | `queues.md#laravel-cloud`, `queues.md#drivers` |
| Files | S3-compatible object storage (Cloud Object Storage or an `s3` disk), private bucket plus a public bucket behind a CDN (`AWS_URL` = CDN domain), keys under `tenants/{id}/...` | `filesystem.md`, `deployment.md#what-goes-on-the-server` |
| Course video | A dedicated video provider (for example Mux, Cloudflare Stream or Bunny Stream; chosen in the Learning architecture), with signed playback. Upload and processing webhooks arrive on `Bare` routes (`routing.md#the-default-route-files`). | Never served from our object storage or our app |
| Observability | OpenTelemetry traces through `OTEL_EXPORTER_OTLP_*`, `OTEL_SERVICE_NAME=<app>-<role>`, `OTEL_RESOURCE_ATTRIBUTES=deployment.environment.name=<env>` | `tracing.md#exporting-traces` |
| Logs | JSON to stderr, with `tenant` and request ID on every line | `logging.md`, `context.md#adding-to-the-context` |
| Metrics | Phase 1: Cloud metrics. Phase 2: Prometheus. Queue depth from `queue.From(ctx).Sizes(...)`. | `queues.md#counting-jobs`. The framework documents no metrics exporter (D4). |

**Connection budget.**
- Each process keeps up to `DB_MAX_CONNECTIONS` pooled connections (default 10) on the default connection, and `MaxConnections` on each named connection (`database.md#defining-more-connections`).
- Because every tenant request holds a connection for its whole length (ADR-0004), the budget is computed and checked in review for every scaling change:

```
Σ over roles ( max_replicas(role) × (DB_MAX_CONNECTIONS(role) + Σ named MaxConnections) )
   ≤ PgBouncer max_client_conn
PgBouncer default_pool_size × databases ≤ 0.8 × Postgres max_connections
```

Starting proposal (to tune with load tests):

| Role | Max replicas | Max connections |
|---|---|---|
| `web-storefront` | 20 | 20 |
| `web-backoffice` | 6 | 15 |
| `api` | 10 | 15 |
| each `worker-<module>` | 10 | concurrency + 2 |

That is about 900 client connections into PgBouncer, multiplexed onto about 100 to 150 server connections.

### 4. Phase 1: Laravel Cloud. Phase 2: Kubernetes.

**Phase 1, Laravel Cloud** (`deployment.md#deploying-to-laravel-cloud`). Cloud documents:
- autoscaling and scale-to-zero;
- preview environments for every pull request;
- managed Postgres and Valkey;
- managed queues that scale workers on depth, latency and throughput (`queues.md#running-workers-on-laravel-cloud`);
- a scheduler toggle;
- object storage, managed WebSockets (Reverb), and zero-downtime rollouts.

Settings:
- Build commands: `npm ci && npm run build`, then `go build -o app .`.
- Deploy commands: `./app migrate --force`, then one `./app migrate --force --database <silo>` for each `TENANT_SILO_CONNECTIONS` entry. Cloud runs the deploy commands once per deploy.
- Enable the Scheduler toggle on one cluster. When several instances run it, `OnOneRunner` with a shared `CACHE_STORE` keeps each task to one run.

**Phase 2, Kubernetes.**
- One `Deployment` per role, all using the same image (one tag per release).
- HPA on CPU and RPS for web and API.
- **KEDA** for workers. The scaler is either Redis list length or, to avoid depending on undocumented Redis key names, a metrics-API scaler on an internal endpoint that returns `queue.From(ctx).Sizes(...)` per queue (D3).
- The scheduler is a `Deployment` with one replica that runs `schedule:run` every minute, or a `CronJob`.
- Migrations run in a pre-deploy `Job`.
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
- Nothing in the code depends on Cloud. The `cloud` queue connection becomes `redis` with an env change.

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
                 │  Postgres primary ──▶ read replicas          │        │ Redis/Valkey│ cache, sessions,
                 │  (pool DB: all pooled tenants + registry)    │        │             │ locks, rate limits
                 │  silo DBs (enterprise tenants)               │        └─────────────┘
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
| local | `npm run dev` / `laravel dev` (server, worker, scheduler, Vite) | Seeders with 2 demo tenants (one pool, one "silo" on a second local database) | `reverb:start` locally |
| CI | GitHub Actions + Postgres service | `RefreshDatabase` test copies, RLS role created (ADR-0004 V2) | `scripts/verify.sh` |
| preview (per PR) | Cloud preview environments | Fresh database, seeded demo tenants | Wildcard subdomain for tenant hosts (D6) |
| staging | Cloud (Phase 1) / cluster namespace (Phase 2) | Anonymised or synthetic data, one silo | Same roles as production, at minimum size |
| production | Cloud (Phase 1) / Kubernetes (Phase 2) | Live | Promotion of the artefact that passed staging |

### 8. Migration strategy

- Migrations are forward-only (`migrations.md`). Zero-downtime rollouts run the old and new binaries side by side, so every migration is **expand/contract**:
  - **Expand:** add nullable columns or columns with defaults, add new tables, and build indexes with `.Online()` in a `NoTransaction` migration (`schema.md#changing-large-tables`). Deploy code that writes both shapes.
  - **Backfill:** in batches, in a job or a `NoTransaction` migration.
  - **Contract:** drop the old columns in a later release, once no running binary reads them.
- Laravel holds a lock while migrating, so concurrent runs are safe (`deployment.md#running-migrations`). Silo databases are migrated in the same deploy step. A failure stops the rollout before traffic shifts.
- `migrate` runs as `app_migrator`, the role with `BYPASSRLS` (ADR-0004).
- `migrate:status --database <conn>` in a post-deploy check detects silo drift.

### 9. Backups and disaster recovery (proposals to confirm)

| Target | Proposal | Mechanism |
|---|---|---|
| RPO, pool database | ≤ 5 minutes | Managed PITR (continuous WAL archiving) |
| RTO, pool database | ≤ 1 hour | Promote a replica, or PITR restore. `DB_WRITE_URL` points at the writer endpoint. |
| RPO/RTO, silo | Per contract (default as pool) | A separate backup schedule per silo |
| Per-tenant restore | ≤ 1 business day | `tenants:export` / `tenants:import` (ADR-0004), from a PITR copy |
| Object storage | Versioning plus cross-region replication | Provider features |
| Redis | Not a source of truth | Cache and sessions can be lost. Queues on Cloud are SQS-backed. |
| Drills | A quarterly restore test | Runbook |

### 10. Secrets management

- Phase 1 uses Cloud environment variables per environment. Phase 2 uses a cloud secret manager synced by External Secrets into Kubernetes `Secret`s. Nothing is committed: `.env` is ignored (`configuration.md`).
- `APP_KEY` is per environment, and Cloud generates it. Rotation uses `APP_PREVIOUS_KEYS` (`encryption.md`).
- The migrator database URL is available only to the deploy step. Runtime roles get the `app_runtime` URL.
- Silo database URLs are separate secrets (`SILO_<NAME>_DATABASE_URL`).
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
4. [ ] Load test before the first paying tenant: confirm the connection budget and the request-transaction overhead.
5. [ ] Write the runbooks: restore, silo onboarding, failover, rotating `APP_KEY`.
