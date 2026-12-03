---
feature: F-001-tenant-isolation
stage: implementation
status: in-progress      # in-progress | done
owner: developer
architecture: ./architecture.md
updated: 2026-12-03
---

# F-001 (delivery half F-001a) — Implementation log

## Tasks
| Task | Status | Files | Notes |
|---|---|---|---|
| T-1 | done | `tests/spikes/b1_session_binding_test.go` | B1 **confirmed** → primary (`ResolveHost` + `Realm`) |
| T-2 | done | `tests/spikes/b5_migrator_test.go` | B5 **confirmed** → primary (`db.Migrator` runner) |
| T-3 | done | `tests/spikes/b9_test_databases_test.go`, `tests/spikes/app_test.go`, `tests/spikes/harness_test.go` | B9 **confirmed with two adjustments** → primary (D-11, D-13), see deviations DV-1, DV-2 |
| T-4 | done | `tests/spikes/b6_request_transaction_test.go` | B6 **confirmed** → primary (request transaction, D-7); C-3 not needed |
| T-5 | done | `tests/spikes/b2_central_handle_test.go` | B2 **confirmed** → D-3 (captured central handle) |
| T-6 | done | `tests/spikes/b3_opened_pool_test.go` | B3 **confirmed** → wrap at `Acquire`; logger is `slog.Default()`; listener passed explicitly (DV-4) |
| T-7 | done | `tests/spikes/b10_stores_test.go` | B10 **confirmed** → nothing to configure |
| T-8 | done | `tests/spikes/b11_background_test.go` | B11 answered: the binding **is carried** (without the transaction) → fixes the AC-6.7 expectation (DV-3) |
| T-9 | done | `tests/spikes/b4_b22_queue_payload_test.go` | B22 **confirmed** → keep the backstop (D-10). B4 **refuted** for lifting the ban → `queue:"model"` ban on tenant jobs stays (C-5) |
| T-10 | done | `tests/spikes/b7_provisioning_test.go` (build tag `roles`) | B7 partial **confirmed with conditions** → roles suite as designed, with three setup details (DV-5) |
| T-11 | done | `database/migrations/2026_12_04_1000xx_*.go` (6), `database/migrations/central.go`, `models/tenant.go`, `models/membership.go`, `models/user.go`, `models/users.go`, `database/factories/tenant.go`, `database/seeders/seeders.go`, `bootstrap/app.go` | AC-17.8: `TestADuplicateStaffEmailIsRefused`. Also `TestCentralUsersAreStaffByDefaultAndNeverEndUsers` (`users_kind_check`) and `TestDeactivatedUsersAreNeitherFoundNorLoggedIn` (provider). Spike B1's stand-in tenant `users` table gained `kind` and `deactivated_at` (rule D-6). |
| T-12 | done | `database/migrations/tenant/tenant.go`, `database/migrations/tenant/2026_12_04_200000_create_users_table.go`, `bootstrap/app.go` (`TenantMigrations()`, services wiring), `services/services.go` | `TestTheTenantSetReachesServicesAndStaysOutOfTheCentralSet` (set reaches `services.From(ctx)`, `Required` in the set, no name in the central set, timestamp format). The AC-17.1/17.2 behaviour is proven once tenant databases exist (T-15, T-17). The tenant `users` columns are in the central table's physical order (D-6). |
| T-13 | done | `tenancy/tenancy.go`, `tenancy/pools/pools.go`, `tenancy/pools/errors.go`, `services/services.go` (`TenantPools`), `models/tenant.go` (`TenantDatabase.Tenant`), `database/factories/tenant.go` (`DBCluster`, `TenantDatabase`); tests `tenancy/tenancy_test.go`, `tenancy/pools/resolve_test.go` | Unit tests of the binding with a stub `Source`: `TestTheIDEncodingRefusesNone` (D-10, AC-6.2 backstop), `TestRunBindsTheTenantAndReleasesTheLease` (AC-1.4), `TestRunRefusesNoneWithoutAcquiring` (AC-1.5), `TestRunRefusesAnotherTenantInsideAUnitButReentersTheSameOne` (AC-1.6), `TestCentralReachesTheDatabaseTheUnitWasEnteredFrom` (AC-2.5), `TestCurrentRereadsAStaleRegistryEntry` (AC-23.9), `TestIsMissingTenantRecognisesOnlyAnUndefinedTable` (C-8), `TestSentinelErrorsCarryNeutralStatuses`; `TestResolveAppliesItsGatesInOrder` (every gate and status, C-13). The AC-named feature tests on real tenant databases are in T-15. Deviations DV-6, DV-7. |
| T-14 | done | `tenancy/pools/registry.go`, `tenancy/pools/credentials.go`, `services/services.go` (env settings), `.env.example`; tests `tenancy/pools/pools_test.go`, `tenancy/pools/credentials_test.go`, `tests/feature/services_test.go` | Real connections to the local server: lease of the tenant database; warm path reuses the pool with no registry read until `RegistryTTL` (AC-14.x basis); unreachable database → neutral `ErrUnavailable` while another tenant works (AC-23.5 mechanism); idle and LRU eviction never closes a leased pool (D-9); 20 concurrent cold acquires share one pool (`-race`); `derived:v1` logs in as a role created with `DerivedPassword`; `local` refused in production, `sm:` and unknown forms refused; no error text, `%+v`/`%#v` rendering or log line holds `postgres://`, `user:password@`, the derived password, the key or the missing database's name. DV-4 applied (`slog.Default()` logger, no listener, encrypter wrapped per `Acquire`). Deviation DV-8. |
| T-15 | in progress | | Wave 1 |
| T-16 … T-32 | not started | | Later waves |

## Spike results (architecture.md §11)

Every spike is a Go test in `tests/spikes/` (D-14) run against the local PostgreSQL 16. Stand-ins for the design's pieces (`hostBinding` for `ResolveHost`, `realmCheck` for `Realm`, `requestTransaction` for `Scope`'s transaction, `spikeTenants` for `pools.Source`, `enterTenant`/`centralOf` for `Run`/`Central`, `spikeTenantID` for `tenancy.ID`) live in the test package. No production code was changed. Run them with `go test -race ./tests/spikes/` and `go test -tags roles ./tests/spikes/ -run B7`.

### T-1 — B1: tenant binding before the session (confirmed → primary)
- **Question.** Does a global middleware prepended with `m.Global.Prepend` that calls `next(r.WithContext(pool.Context(r)))` change the context that `StartSession`, `auth.Session` and the user provider's `Find` receive? Does `auth.WithUser(r, nil)` after `auth.Logout` make the rest of the request a guest?
- **Evidence.**
  - `TestB1SessionLoadsEndUsersFromTheBoundTenantDatabase`: a login on `a.tenant.test` loads user 100 from A's database. `GET /me` returns A's user and `current_database()` = A's database. With the binding removed (mutation run), the same test fails with `*db.NotFoundError` on `users`, so the provider really reads the bound database.
  - Same test: the session cookie replayed on `b.tenant.test`, where B has a user with the **same ID and password hash**, resolves B's user without the realm check. With the realm check (`auth.Logout` then `auth.WithUser[models.User](r, nil)`), the request is a guest (`404`, `AssertGuest`), and the session is gone on A too.
  - `TestB1PlatformHostsStillLoadCentralUsers`: platform hosts keep loading central staff, and a central identity (missing realm marker = `central`, D-8) on a tenant host is refused.
  - Docs: `middleware.md#global-middleware`, `middleware.md#ordering`, `authentication.md#finding-users-yourself`; `go doc auth.WithUser`, `go doc auth.Session` (the session also stores a signed fingerprint of the password hash, so a replay only resolves a user whose hash is identical; `Realm` is still required).
- **Decision.** Primary design: `tenancy.ResolveHost` (global, prepended) + `tenancy.Realm` + `MarkRealm`. The fallback middleware is not needed. **No escalation.**

### T-2 — B5: `db.Migrator` on an opened pool (confirmed → primary)
- **Evidence.**
  - `TestB5MigratorRunsATenantSetOnAnOpenedPool`. While a migration runs, `pg_locks` shows an advisory lock on the tenant database. Migrations are recorded in the **tenant** database's own `migrations` table, and the central `migrations` row count is unchanged. A `NoTransaction` migration runs `create index concurrently` (impossible inside a transaction). The failing third migration stops the run: its table is rolled back, the fourth never runs, and the first two stay applied. `Starting` saw exactly the first three names. The error names the migration: ``migration `…_create_beta_then_fail` failed: boom``. `Status` with the first migration removed reports it with `Registered=false` and its batch, and the failed one as pending. `Migrate` on a transaction returns an error.
  - `TestB5ConcurrentMigratorsApplyEachMigrationOnce`: two `Migrate` calls on two pools run a slow migration exactly once, with no error.
  - Docs: `go doc db.Migrator`, `Migrator.Migrate`, `Migrator.Status`, `db.Migration`, `db.MigrationStatus`.
- **Decision.** Primary: `tenants:migrate` and the test database set use `db.Migrator`. `failed_migration` comes from `Starting` (the error text also contains it).

### T-3 — B9: tenant test databases beside `RefreshDatabase` (confirmed with two adjustments → primary)
- **Evidence.**
  - `TestB9TenantTransactionsAreReachedByEveryEntryPoint`:
    - the central test database name is read from `client.Context()` with `select current_database()` (`ecom_test_1`);
    - extra databases `<central>_<suffix>` are created and migrated beside it;
    - each is opened with `StatementSavepoints: true`, and a transaction is begun on it;
    - a service registered on the application and replaced from `client.Context()` is reached by requests, `client.Command`, `client.Attempt` and `workflowtest.Start`/`Resume` (both workflow steps, before and after a wait). Each lands in its own tenant transaction, and nothing is visible outside it;
    - a duplicate-key insert in a tenant transaction is a `422`, and the transaction stays usable (D-13).
  - `TestB9TenantTestTransactionsMustBeAsCommitted`: inside a **raw** tenant test transaction, `queue.Dispatch` is never pushed, because it waits for a commit that never comes. Marked `AsCommitted()`, it is pushed. **The same holds for `r.Background` and `laravel.Background`**: the first B11 run hung on a raw transaction. See DV-1.
  - `TestB9OutsideStaysInsideAnAsCommittedTenantTestTransaction`: `db.Outside` **leaves** a raw tenant test transaction (the row is committed) but **stays inside** an `AsCommitted` one, exactly as `RefreshDatabase` documents for the central test transaction.
  - `TestB9ConcurrentRequestsInOneTest`: 30 concurrent requests to two tenants all succeed (`-race`), **provided** the fake binds with `db.Concurrent`. Without it, concurrent requests that open a nested `db.Transaction` on the same tenant transaction fail with `db.ErrSavepointOpen` (28 of 30 failed). Plain statements without a nested transaction succeed either way. See DV-2.
  - Docs: `go doc laraveltest.RefreshDatabase`, `go doc DB.AsCommitted`, `go doc db.Concurrent`, `database.md#concurrent-work-in-a-transaction`, `services.md#testing-with-services`, `workflows.md#testing`.
- **Decision.** Primary `tenancytest` design (D-11, D-13), with DV-1 and DV-2. The committed-mode-for-everything fallback is **not** needed. Because of DV-1, the "`TRUNCATE` on set acquisition when `db.Outside` leaves the transaction" sub-fallback is also not needed for tx mode. Committed mode keeps its `TRUNCATE` at cleanup (D-12).

### T-4 — B6: request transaction in a route-group middleware (confirmed → primary)
- **Evidence.**
  - `TestB6RequestTransactionCommitsOrRollsBackWithTheResponse`, on a real tenant pool. A route-group middleware wraps `next(r.WithContext(ctx))` in `db.Transaction` and returns an error when `res.Status >= 500`. A handler that writes and then fails (`500`) leaves no row. So does a handler whose **lazy `inertia.Func` prop** fails. A `422` and a `200` commit.
  - Same test: `inertia.Middleware` (web group, outside the route group) still renders. Eager and lazy props are both resolved **inside** the request transaction (`db.InTransaction` is true in the lazy prop), so nothing queries the ended transaction after `next` returns.
  - Same test, on `queuetest`: a job dispatched in a rolled-back request is not recorded; jobs from committed requests are.
  - `TestB6DispatchInsideATenantPoolTransactionWaitsForItsCommit`, on the real `database` queue: a rollback leaves `jobs` unchanged, and a commit adds exactly one row.
  - Docs: `middleware.md#middleware-and-responses` (`next` always returns a response with its status), `go doc inertia.Render`, `go doc queue.Dispatch`, `go doc db.Transaction`.
- **Decision.** Primary: request transaction (D-7). C-3 (per-action transactions) does not apply.

### T-5 — B2: named `central` connection vs captured handle (confirmed → D-3)
- **Evidence.**
  - `TestB2NamedCentralConnectionIsOutsideTheTestTransaction`. A named connection built from `DATABASE_URL`, as production would configure it, points at the **development** database (`corevia`). One built from the resolved `cfg.Database.URL` points at the test copy `ecom_test_1`, but on its own pool, **outside** the test transaction. Neither sees a user created in the test.
  - `TestB2CapturedCentralHandleWorksFromEveryEntryPoint`: a handle captured with `db.From(ctx)` before binding the tenant reads that user from inside the tenant unit. It works from a request (inside a tenant request transaction), a command, `client.Attempt` and a sync `queue.Dispatch`, with the tenant bound to a pool or to a test transaction.
  - Docs: `go doc db.Connection`, `go doc db.From`, `database.md#using-more-than-one-database`.
- **Decision.** D-3 as approved (OQ-1). The ADR-0008 B2 fallback (a central `*db.DB` built in `services.New`) is not needed.

### T-6 — B3: encrypter, listener and logger on opened pools (confirmed → wrap at `Acquire`)
- **Evidence.**
  - `TestB3OpenedPoolsNeedTheApplicationsEncrypter`. Without an encrypter, writing a `crypt.Encrypted` field fails with "a crypt.Encrypted column needs an encrypter, but this connection has none". `crypt.From(client.Context())` is available at acquire time. `pool.WithEncrypter(...)` round-trips the value and stores ciphertext.
  - `TestB3OpenedPoolsGetNoListenerOrLoggerUnlessConfigured`: `Options.QueryListener` does **not** see an opened pool's queries. `db.Config.Listener` and `db.Config.Logger` do, and the logger receives a `DEBUG query` record without bound values.
  - Docs: `go doc DB.WithEncrypter`, `go doc crypt.From`, `database.md#listening-for-queries` ("For a connection you open yourself with `db.Open`, set the `Listener` field"), `logging.md` ("Laravel makes its logger the default `slog` logger").
- **Decision.** As designed, wrap at `Acquire` with `WithEncrypter(crypt.From(ctx))`. See DV-4 for the logger and listener.

### T-7 — B10: framework stores under a tenant binding (confirmed → nothing to configure)
- **Evidence.**
  - `TestB10DatabaseStoresIgnoreTheTenantBinding`. A tenant pool is bound by a global middleware **before** `StartSession`. A request then writes the `database` session, `cache.Put`, `cache.Add` and `cache.Increment`, a `cache.Lock`, and a `database` queue push. All land in the central `sessions`, `cache`, `cache_locks` and `jobs` tables, inside the central test transaction; nothing is committed outside it.
  - Same test: the worker (`queue:work --stop-when-empty`) runs a tenant job whose middleware binds the tenant pool, and writes its failure to central `failed_jobs`. The tenant database has none of these tables, so a misrouted write would have failed the request.
  - Code reading (`go.laravel.com` v0.1.1): every store queries `.On(store.conn)` or `.On(store.conn.Within(ctx))`; `go doc DB.Within`.
- **Decision.** Nothing to configure. The production plan (Redis, Cloud queues; ADR-0006) is unaffected.

### T-8 — B11: binding in background work (answered → fixes the AC-6.7 expectation)
- **Evidence.** `TestB11BackgroundWorkKeepsTheTenantBinding` (stable over repeated `-race` runs).
  - **Real tenant pool with a request transaction** (production shape). `db.Outside(r)`, `r.Background` and `laravel.Background` all run on **tenant A's own database, outside the transaction**. A goroutine that uses `r` after the response gets `context canceled`.
  - **`AsCommitted` tenant test transaction** (tx mode). `r.Background` and `laravel.Background` run inside the test transaction, as on the central test database. `db.Outside` **inside a nested `db.Transaction`** fails with `db.ErrSavepointOpen`. A late goroutine gets `context canceled`. `TestDbg…` (deleted after recording) showed that the central `RefreshDatabase` transaction fails `db.Outside` inside a nested transaction in exactly the same way, so this is framework parity, not a tenancy defect.
  - **No binding.** Reading a tenant table fails with SQLSTATE `42P01` (undefined table), as C-8 expects.
  - Docs: `go doc web.Request.Background`, `go doc laravel.Background` ("preserves values from ctx while dropping its cancellation and transaction"), `go doc db.Outside`.
- **Decision.** C-10's first branch holds. Background work started without re-entering `tenancy.Run` reaches tenant A's own database, never another one. See DV-3 for the test expectation and the lease note.

### T-9 — B22 and B4: queue payload encoding and model reload (B22 confirmed; B4 refuted)
- **B22 evidence.**
  - `TestB22AZeroTenantIDIsNeverQueued`. A `tenancy.ID` stand-in whose `MarshalJSON` refuses `0` makes `queue.Dispatch`, `queue.Bulk` (with one `None` job among valid ones) and a **queued listener** (`event.Dispatch` with a `laravel.ListenQueued` listener) return the encoding error. This holds on the `database` and `sync` connections, and `jobs` is unchanged. A non-zero ID dispatches.
  - `TestB22TheQueueFakeRefusesNoneToo`: the same refusal on `queuetest`, with `AssertNothingPushed`.
  - The error reads `queue: the job … couldn't be encoded: … spike: tenant ID is None`, so `errors.Is` matches the sentinel.
- **B4 evidence.**
  - `TestB4ModelFieldsAreReloadedBeforeJobMiddleware`. A tenant job with a `queue:"model"` field and tenant-binding middleware, run by the worker, fails **before its middleware runs**. The worker reloads the model on the central connection, gets `relation "spike_probes" does not exist`, and adds one row to `failed_jobs`.
  - Docs: `queues.md` (models in jobs: "Before `Handle` runs, the worker reads the row again"; the only alternative is a **named** connection in the tag, which cannot point at a per-tenant pool).
- **Decision.** B22: keep the `MarshalJSON` backstop (D-10). It also covers queued listeners. B4: the ban on `queue:"model"` fields in tenant jobs stays (C-5). The job-registry guard (T-29) enforces it.

### T-10 — B7 partial: non-superuser provisioning (confirmed with conditions → roles suite as designed)
- **Evidence.** `TestB7ANonSuperuserProvisionerCreatesAndDropsATenant` (build tag `roles`; needs a superuser `DATABASE_URL` for the role setup step, as `scripts/ci/roles.sql` will).
  - A `LOGIN CREATEDB CREATEROLE` provisioner, not a superuser, **cannot** create a database owned by `tenant_migrator` until it is a member: `must be able to SET ROLE` (42501). With `GRANT tenant_migrator TO tenant_provisioner WITH SET TRUE, INHERIT FALSE`, it creates the tenant roles and the databases.
  - `REVOKE CONNECT … FROM PUBLIC` run by the provisioner, a non-owner, is **silently a no-op** (a PostgreSQL warning, not an error). `pg_database.datacl` still gives PUBLIC `Tc`. The **owner** (`tenant_migrator`) must run the `REVOKE`/`GRANT CONNECT`, after which the ACL is `{migrator=CTc, t_1_app=c}`.
  - `ALTER DEFAULT PRIVILEGES FOR ROLE tenant_migrator` is refused to the provisioner without `INHERIT` (42501). Run by the migrator itself, it works: a table the migrator creates is usable for DML by `t_<id>_app`, which cannot create tables.
  - `t_1_app` connecting to `t_2` is refused with `FATAL: permission denied for database` (42501). `db.FailureOf` classifies it as **`ConnectionFailure`**, the same as a wrong password. A missing database is **`MissingDatabase`**.
  - `DROP DATABASE … WITH (FORCE)` is refused to a non-owner (`must be owner`). The owner is refused while another role is connected (`permission denied to terminate process`) until it has **`pg_signal_backend`**. The provisioner can also drop through `SET ROLE tenant_migrator`, and it drops the roles it created.
  - The pgx connect error text names the user and the database (never the password).
- **Decision.** Roles suite and `CreateDatabase` as designed, with the setup details in DV-5. Production provisioning stays with COR-05 (B7 remainder).

## Deviations from the design
Every change from `architecture.md` and why. None changes an approved decision or an AC. They are local adjustments that the spikes showed are needed.
- **DV-1 (D-11, `tenancytest` tx mode): the fake `Source` binds `tx.AsCommitted()`, not the raw transaction.**
  - Without it, `queue.Dispatch`, `workflow.Start`, `r.Background`, `laravel.Background` and `db.AfterCommit` inside a tenant test transaction wait for a commit that never happens, so they silently never run.
  - `RefreshDatabase` does the same for the central transaction (`go doc DB.AsCommitted`).
  - Side effect: `db.Outside` stays inside the tenant test transaction. So the B9 sub-fallback "`TRUNCATE` on set acquisition" is not needed for tx mode.
- **DV-2 (D-11): the fake `Source` binds with `db.Concurrent(...)`.** Concurrent requests to one test tenant share its single transaction, and their request transactions (savepoints, D-7) must take turns. This is what `database.md#concurrent-work-in-a-transaction` prescribes. The production `Registry` is unaffected: it hands out real pools.
- **DV-3 (AC-6.7 test, C-10): the expectation is fixed per mode.**
  - Committed mode (production shape): `r.Background`, `laravel.Background` and `db.Outside` started from a tenant request reach tenant A's own database, outside the request transaction. A goroutine using `r` after the response fails with `context canceled`. A context without the binding fails with `42P01`.
  - The `db.Outside` sub-case **must run in committed mode**, because in tx mode it fails with `ErrSavepointOpen` inside the request transaction (framework parity with `RefreshDatabase`).
  - Note for T-14 and T-18: background work keeps the pool binding after `Run` has released its lease. So lazy eviction (D-9) can close that pool under running background work. The failure mode is an error on a closed pool, never another tenant's database. The AGENTS.md rule (re-enter `tenancy.Run`) stays the contract. T-14 should keep a closed pool's error classified as `ErrUnavailable`.
- **DV-4 (B3, §3.3): pool logger and listener.**
  - Opened pools get `Logger: slog.Default()`, which is the application's logger (`logging.md`), so tenant queries log at `debug` like central ones.
  - There is no runtime accessor for `Options.QueryListener`. The app defines none today, so the `Registry` sets no `Listener`. If one is added later, `bootstrap` must pass the same function to both `Options.QueryListener` and `services.New`.
  - Related: opened pools also lack the app's morph registry (`DB.WithMorphs`). No model uses polymorphic relations yet. T-14 adds `WithMorphs` if `Options.Morphs` becomes non-empty.
- **DV-5 (B7, §10 `scripts/ci/roles.sql` and §4.9 `CreateDatabase`): ownership-bound steps.**
  - `roles.sql` (superuser) adds `GRANT tenant_migrator TO tenant_provisioner WITH SET TRUE, INHERIT FALSE` and `GRANT pg_signal_backend TO tenant_migrator`.
  - `CreateDatabase` runs `CREATE ROLE` and `CREATE DATABASE … OWNER tenant_migrator` as the provisioner. It runs `REVOKE`/`GRANT CONNECT`, `ALTER DEFAULT PRIVILEGES` and `DROP DATABASE … WITH (FORCE)` **as the owner**, either on a migrator connection or after `SET ROLE tenant_migrator` on the provisioner's session.
  - `CreateDatabase` must verify the result in `pg_database.datacl`, because a non-owner `REVOKE` fails silently.
  - Locally, the `postgres` superuser covers all of this unchanged.

## Notes for later tasks
- **Roles in CI.**
  - Only T-10 (B7) needs non-superuser roles. Its spike is behind build tag `roles` and needs a superuser `DATABASE_URL` to create the roles. T-31 promotes it into `tests/roles` with `scripts/ci/roles.sql`.
  - All other spikes need only `CREATEDB` for their scratch databases, as `RefreshDatabase` already does. The CI `verify` job's `postgres` superuser covers that.
- **Spike database names** are `<central test database>_<suffix>`, dropped at test cleanup, so parallel test binaries never collide. Spike roles are `<central test database>_<name>`.
- **D-14.** The spike tests stay in `tests/spikes/` as guards of the framework behaviour that the design relies on, until each is promoted into the feature test named in the test plan (T-13 to T-22, T-31) or deleted before review. Pure experiments (two `zz_debug_test.go` diagnostics) were deleted after their results were recorded above.
- **Time.** The ten spikes took about 1.5 hours of agent time, against the plan's estimate of about 5.5 developer-days.

## Verification
Summary of the last `scripts/verify.sh` run:
```
scripts/verify.sh (full: Go and frontend), 2026-12-03, exit 0, 16.7 s
==> gofmt / go vet / go build        ok
==> go test
ok   app/tests/feature   0.241s
ok   app/tests/spikes    4.962s
==> frontend types / lint/format / build   ok
All checks passed.

Also run: go test -count=1 -race ./tests/spikes/            ok
          go test -count=1 -race -tags roles ./tests/spikes/  ok (includes B7)
          go vet -tags roles ./tests/spikes/                  ok
```

## Handoff to QA
- How to run it / sample data: not yet. Only the spikes (T-1 to T-10) are done. `go test -race ./tests/spikes/` and `go test -tags roles ./tests/spikes/ -run B7` (the latter needs a superuser `DATABASE_URL`).
- Risky areas QA should focus on: not yet applicable.
