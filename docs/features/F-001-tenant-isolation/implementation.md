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
| T-14 | done | `tenancy/pools/registry.go`, `tenancy/pools/credentials.go`, `services/services.go` (env settings), `.env.example`; tests `tenancy/pools/pools_test.go`, `tenancy/pools/credentials_test.go`, `tests/feature/services_test.go` | Real connections to the local server: lease of the tenant database; warm path reuses the pool with no registry read until `RegistryTTL` (AC-14.x basis); unreachable database → neutral `ErrUnavailable` while another tenant works (AC-23.5 mechanism); idle and LRU eviction never closes a leased pool (D-9); 20 concurrent cold acquires share one pool (`-race`); `derived:v1` logs in as a role created with `DerivedPassword`; `local` refused in production, `sm:` and unknown forms refused; no error text, `%+v`/`%#v` rendering or log line holds `postgres://`, `user:password@`, the derived password, the key or the missing database's name. DV-4 applied (`slog.Default()` logger, no listener, encrypter wrapped per `Acquire`; `TestLeasesCarryTheApplicationsEncrypter`, added in T-15). The race detector later found a read of the cached row outside the lock; fixed in its own commit (the reference and the pool/tenant snapshot are now taken together under the lock). Deviation DV-8. |
| T-15 | done | `tenancy/tenancytest/tenancytest.go`, `tenancy/tenancytest/databases.go`, `tenancy/tenancytest/selfcheck.go`, `tenancy/tenancytest/fixture/fixture.go` (probe table and model only); tests `tests/feature/tenancytest_test.go`, `tests/feature/tenancy_context_test.go` | AC tests as in §8: AC-1.1 `TestRecordsCreatedInATenantAreStoredOnlyInItsDatabase`, AC-1.4 `TestCurrentTenantIsTheTenantOfTheUnit`, AC-1.5 `TestNoTenantContextAnswersNone`, AC-1.6 `TestEnteringAnotherTenantInsideAUnitFails`, AC-2.1 `TestReadingATenantTableWithoutATenantIsRefused`, AC-2.2 `TestWritingATenantTableWithoutATenantIsRefused`, AC-2.3 `TestUpdatingOrDeletingByIDWithoutATenantIsRefused`, AC-2.5 `TestPlatformCodeReadsTheRegistryWithoutATenant`, AC-4.1 `TestRawReadsInTenantBSeeNoneOfTenantAsRows`, AC-4.2 `TestRawWritesInTenantBLandOnlyInTenantB`, AC-4.3 `TestRawUpdateOrDeleteByTenantAsIDLeavesTenantAUnchanged`, AC-4.7 `TestRawStatementWithoutATenantFails`, AC-23.1 `TestEachTenantReadsAndWritesOnlyItsOwnDatabase`, AC-23.8 `TestCentralTablesAreNotReachableThroughTheTenantBinding`, AC-23.9 `TestCurrentReturnsOnlyTheContextsTenant`; AC-21.1 `TestNewTenantCreatesAnActiveRegistryEntry`, AC-21.2 `TestTwoTenantsHaveDifferentIDsAndSlugs`, AC-21.3 `TestNewTenantCanBeTheHouseTenant`, AC-21.5 `TestNoTenantCreatedForTestsEqualsNone`, AC-21.6 `TestANewTenantHasAnEmptyDatabaseAtTheCurrentSchema`, AC-21.7 `TestTwoTenantsPointToTwoDatabases`, AC-4.6 `TestTheSelfCheckFailsWhenTwoTenantsShareADatabase` and `TestTheSelfCheckFailsWhenATenantDatabaseHasCentralTables` (recorder `testing.TB`). Also: `TestAPassingSelfCheckReportsNothing`, `TestAFifthTenantWithADatabaseFailsTheTest` (C-4), `TestTenantOptionsReachTheRegistryGates`, `TestTenantTestTransactionsRollBackAfterEachTest`, `TestCommittedModeUsesRealPoolsAndTruncatesAtCleanup` (D-12), `TestScratchDatabasesAreEmptyAndDroppedAtCleanup`, `TestAfterCommitWorkRunsInATenantTestTransaction` (DV-1), `TestConcurrentUnitsShareATenantTestTransaction` (DV-2). DV-1 and DV-2 are mutation-checked (each test fails without them). AC-21.4 (production refusal) is implemented in `NewTenant` but tested with `tenants:demo` in T-26, as §8 plans. Deviation DV-9. |
| T-16 | done | `tenancy/http.go` (`Scope`, `CurrentMembership`, request transaction, neutral 503), `tenancy/unavailable_internal_test.go`, `tenancy/tenancytest/identity.go` (`Staff`, `ActingAsStaff`), `tenancy/tenancytest/fixture/routes.go` (`Option`), `tenancy/tenancytest/fixture/probes.go`; tests `tests/feature/tenancy_requests_test.go` | AC-2.4 `TestTenantScopedRouteWithoutATenantAnswers404`, AC-3.1 `TestShowingAnotherTenantsRecordAnswers404`, AC-3.2 `TestUpdatingAnotherTenantsRecordAnswers404AndChangesNothing`, AC-3.3 `TestDeletingAnotherTenantsRecordAnswers404AndKeepsIt`, AC-3.4 `TestIndexListsOnlyTheCurrentTenantsRecords`, AC-3.5 `TestAnotherTenantsIDAndAMissingIDGetTheSameResponse` (JSON and HTML, `APP_DEBUG=false`; the Inertia error page echoes the request URL, which the comparison masks), AC-3.6 `TestReferencingAnotherTenantsRecordFailsValidation`, AC-3.7 `TestARequestThatEndsWithAServerErrorStoresNothing` (committed), AC-5.1 `TestTheSameSlugIsAcceptedInAnotherTenant`, AC-5.2 `TestADuplicateSlugInTheSameTenantIsAValidationError`, AC-23.3 `TestATenantWithoutADatabaseGetsTheNeutralError`, AC-23.5 `TestAnUnreachableTenantDatabaseGetsTheNeutralErrorWhileOthersWork` (committed, concurrent; even the debug page names neither the database nor the driver error), AC-24.5 `TestATenantBehindTheRequiredSchemaGetsTheNeutralError`. DV-3 classification: `TestAQueryOnAClosedPoolCountsAsUnavailable`. Mutation-checked: without the rollback AC-3.7 fails; without the neutral conversion AC-23.3 fails. Deviations DV-10 to DV-12. |
| T-17 | done | `tenancy/http.go` (`ResolveHost`, `ErrNotTenantHost`, `Realm`, `MarkRealm`), `bootstrap/app.go` (`Realm` after `auth.Session`), `tenancy/tenancytest/identity.go` (`EndUser`), `tenancy/tenancytest/fixture/routes.go` (host lookup, `ResolveHost` prepended), `tenancy/tenancytest/fixture/sessions.go` (login, me); tests `tests/feature/tenancy_identity_test.go` | AC-17.1 `TestTheSameEndUserEmailMakesTwoAccountsInTwoTenants`, AC-17.2 `TestADuplicateEndUserEmailInOneTenantIsRefused`, AC-17.3 `TestEndUserLookupByEmailReturnsOnlyTheTenantsAccount`, AC-17.4 `TestAnEndUserOfTenantAIsUnknownInTenantB` (real session login on A's host; B has an end user with the **same ID and password hash**; guest and 404 on B, and the session is gone on A too), AC-17.5 `TestStaffWithoutAMembershipGet404`, AC-17.6 `TestStaffWithTwoMembershipsSeeEachTenantSeparately`, AC-17.7 `TestInvitedOrDeactivatedMembershipsGet404` (same body as no membership), AC-17.8 (T-11), AC-17.9 `TestStaffAndEndUserWithTheSameEmailStayDistinct` (lookups in both databases; real logins in two browsers; the realm swap logs out both ways; `ActingAs` staff on a tenant host is a guest), AC-17.10 `TestOperatorsGet404InEveryTenant` (even with memberships). Mutation-checked: without `Realm` in the web group, AC-17.4 and AC-17.9 fail. Deviation DV-13. |
| T-18 | done | `tenancy/jobs.go` (`Scoped`, `Job`), `tenancy/dispatch.go` (`Dispatch`, `Bulk`, `StartWorkflow`, `StartWorkflowOnce`, `KeyPrefix`, `ID.String`), `tenancy/tenancytest/fixture/jobs.go` (`TouchProbes`, `ProbeCreated`, `AuditProbe` queued listener), `tenancy/tenancytest/fixture/background.go` (`Observations`, background-work route), `tenancy/tenancytest/fixture/routes.go` (registers the job, listener and service); tests `tests/feature/tenancy_jobs_test.go`, `tenancy/tenancy_test.go` | AC-6.1 `TestATenantJobSeesOnlyItsTenantsData` (dispatched with `tenancy.Dispatch` inside A, attempted from the fake's record; same probe IDs in A and B), AC-6.2 `TestDispatchingATenantJobWithoutATenantFails` (`Dispatch` and `Bulk` → `ErrNoTenant`, nothing pushed; the workflow half is in T-19) and `TestDispatchingForAnotherTenantInsideAUnitFails` (AC-1.6 dispatch variant: `ErrTenantSwitch`, nothing pushed; a central context may dispatch for A and B), AC-6.3 `TestATenantJobWithoutATenantFailsWithoutRunning` (real `database` queue and `queue:work --stop-when-empty`; the payload is forged in `jobs` because `tenancy.ID` cannot encode `None`; `failed_jobs.error` names the missing tenant; no probe written) and `TestTheJobMiddlewareFailsAJobWithoutATenantBeforeItRuns`, AC-6.4 `TestAQueuedListenerSeesOnlyItsTenantsData` (end to end through `event.Dispatch` on the sync queue, and through `client.Attempt`), AC-6.7 `TestBackgroundWorkWithoutReEnteringNeverReachesAnotherDatabase` (committed, DV-3: `db.Outside`, `r.Background` and `laravel.Background` reach A's own database; a goroutine using `r` after the response is cancelled; work without the binding is refused), AC-23.6 `TestAJobForAnUnreachableTenantFailsWithTheReasonWhileOthersRun` (first attempt retryable; the last fails with `ErrUnavailable` and "tenant <id>: tenant database unavailable", without the database name; B's job succeeds). Deviation DV-14. |
| T-19 | done | `tenancy/tenancytest/fixture/workflow.go` (`ProbeFlow`, `ProbeFlowToken`), `tenancy/tenancytest/fixture/routes.go` (registers it); tests in `tests/feature/tenancy_jobs_test.go` | AC-6.5 `TestEveryWorkflowStepRunsInItsTenantIncludingAfterAWait` (`workflowtest.Start`, `Resume`; the step after the wait sees the probe A gained during the wait; B, with the same probe IDs, is untouched) and `TestStartWorkflowOnceKeysIncludeTheTenant` (real memory store: the same key for A and B starts two runs; A's second start finds A's run). AC-6.2 workflow half: `TestStartingATenantWorkflowWithoutItsTenantFails` (`StartWorkflow` and `StartWorkflowOnce` with `None` → `ErrNoTenant`, for B inside A → `ErrTenantSwitch`, `AssertNothingStarted`; a valid start carries the `tenant` attribute). The token a tenant's run waits for is prefixed with `tenancy.KeyPrefix`, like `StartOnce` keys. |
| T-20 | done | `tenancy/each.go` (`Each`, `EachOption`, `IncludeSuspended`), `tenancy/tenancytest/fixture/commands.go` (`fixture:probes-touch`, `Schedule`, `TouchEveryTenant`), `tenancy/tenancytest/fixture/routes.go` (registers the command and schedule); tests `tests/feature/tenancy_schedule_test.go` | AC-7.1 `TestAPerTenantTaskRunsOnceForEachEligibleTenant` (`queuetest`: exactly one push each for an active and a trial tenant, none for pending-payment or cancelled; each `Attempt` sees only its own tenant), AC-7.2 `TestAFailingTenantDoesNotStopTheOthers` (A unreachable; B's unit completes; the joined error is tagged with A's ID only and matches `ErrUnavailable`), AC-7.3 `TestSuspendedTenantsAreSkippedUnlessIncluded`, AC-7.4 `TestAPlatformTaskCannotReadTenantTables`, AC-7.5 `TestATenantCommandWithoutATenantExitsNonZero` (exit 1, "No tenant is established." on stderr, no change), AC-7.6 `TestATenantCommandChangesOnlyTheNamedTenant`. Also `TestEachRefusesToFanOutFromInsideATenant` (DV-15). |
| T-21 | done | `tenancy/tenancytest/isolated.go` (`AssertIsolated`, `Resource`, `Between`, `IsolationOption`), `tenancy/tenancytest/fixture/fixture.go` (`CreateProbe`), `tenancy/tenancytest/fixture/probes.go` (leaky `Show` uses the request's own binding when the fixed tenant is the current one); tests in `tests/feature/tenancytest_test.go`, `tests/feature/tenancy_identity_test.go` | AC-19.1 `TestAssertIsolatedPassesForAnIsolatedResource` (probes, every check; both tenants end with their own record and the other direction's raw write), AC-19.2 `TestAssertIsolatedNamesTheLeakingAction` (exactly one failure, naming "show"), AC-19.3 `TestAssertIsolatedNamesBothTenantsWhenTheyShareADatabase` (a `Source` that leases A's database for everyone; the failure names both slugs), AC-19.4 `TestAssertIsolatedDatabaseOnlyForm` (passes for `users`; an injected cross-write fails as "raw write in tenant B"), AC-23.2 `TestAssertIsolatedRunsBothDirections` (`Between(b, a)` with the leaky route fails only in the second direction, owner A / other B), AC-20.2 basis `TestTenantUsersAreIsolated` (database-only form on tenant `users`). Repeated 5× without a collision. Deviation DV-16. |
| T-22 … T-32 | not started | | Later waves |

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

- **DV-6 (T-13, §4.1, realises DV-2): how `Run` binds a test transaction and re-enters a tenant.**
  - `Lease.DB` is a `*db.DB`, so the fake `Source` cannot apply `db.Concurrent` (a context function). `Run` applies it on **first entry when the lease is a transaction** (tests only; production leases are pools, where it would be a no-op anyway).
  - On **same-tenant re-entry**, `Run` passes the unit's captured central handle to `Acquire`, because `db.From(ctx)` is the tenant database by then and `Resolve` must read the central registry. It opens no new branch, so a re-entry inside an open savepoint on the same goroutine fails with `db.ErrSavepointOpen` (parity with `RefreshDatabase`, as recorded in B11) instead of deadlocking.
- **DV-7 (T-13, §3.2, §4.1): small shape choices in the `tenancy` core.**
  - `Current` trusts the registry entry read when the unit began for 30 s, measured with `date.Now` from the unit's start, and re-reads it through `Central` afterwards. 30 s is a package constant equal to the `TENANT_REGISTRY_TTL` default, because `pools.Source` does not expose its configuration.
  - The four registry errors (`ErrUnknownTenant`, `ErrNoTenantDatabase`, `ErrUnavailable`, `ErrSchemaBehind`) are defined in `pools`, because `Resolve` returns them and `pools` cannot import `tenancy` (import direction §3.1). `tenancy` re-exports the same values, so `errors.Is` works with either name. A failure with a cause keeps it in an unexported field and has no `Unwrap`, so the debug error page cannot show it either.
  - Statuses and messages: `ErrNoTenant` 404 "No tenant is established."; `ErrUnknownTenant` 404 "Not Found" (the framework's own 404 text); `ErrTenantSwitch` 500; the three 503s "Service temporarily unavailable.".
- **DV-8 (T-14, §3.3): `Registry` details the design leaves open.**
  - Two methods beyond `Acquire`: `Config()` (the `tenancytest` fake applies the same gates with the same settings) and `Close()` (committed-mode cleanup).
  - The cluster's pooler endpoint is used when both `pooler_host` and `pooler_port` are set (ADR-0008 §7.3).
  - The ping has a 5 s timeout. `db.Open` failures keep no cause, because that error may quote the URL. Ping failures keep the driver's connect error, which names the user and database but never the password (B7).
  - A stale row that still names the same location (host, port, pooler, options, database, role, secret form) keeps the open pool. A tenant whose location changed gets a new pool, and the old one is retired and closed at its last release.
  - `local` uses the user and password of `DATABASE_URL`, not the row's `role`.
  - `IdleTimeout` (60 s) and `MaxLifetime` (30 min) are fixed in `services.New`, as §3.3 states them. `APP_ENV` falls back to `production`, so the `local` form fails closed when it is unset.
  - `TENANT_MIGRATOR_*` and `TENANT_PROVISIONER_URL` are not read yet. T-24 and T-26, which use them, add them to `services.New` and `.env.example`.
- **DV-9 (T-15, §3.1, D-11, D-12): `tenancytest` shape.**
  - Signatures: `NewTenant(t, client, options...) models.Tenant`, `Context(t, client, tenant) context.Context`, `Committed(t, client)` (takes `t` like the others, for its cleanup and failures; call it before `NewTenant`), `ScratchDatabases(t, client, n) []string`, and an exported `SelfCheck(t, client)`, so the AC-4.6 tests can run it with a recording `testing.TB`. Options: `House`, `WithStatus(status)`, `Unreachable`, `Behind`, `WithoutDatabase`.
  - `tenancytest/fixture` exists now with only `Probe` and its `isolation_probes` migration, because the context tests need a tenant-owned table that is not dual-homed (C-9). `tenancytest` **always** applies `fixture.Migrations` after the tenant set, so the database set never flips between rebuilds when only some tests use the fixture. Consequence for T-16: `fixture` must not import `tenancytest`.
  - Tenants made with `Unreachable`, `Behind` or `WithoutDatabase` use no test database (their rows name `<central>_unreachable_<id>` / `<central>_behind_<id>`), so they do not count towards the cap of 4.
  - The self-check skips tenants whose current registry status is not enterable (read fresh), since `Run` refuses them by design. Purged and provisioning tenants still get a database (AC-15.3 needs one).
  - Set acquisition truncates rows that a crashed committed-mode run left behind, instead of failing (risk table, §14).
  - Registry rows: cluster `tenancytest-local` (host and port of the test `DATABASE_URL`), `secret_ref = local`, `role = local`, `schema_version` = the newest migration of the production tenant set (the fixture migration does not count).

- **DV-10 (T-16, §3.2, §3.5): no `RenderError`; the tenancy middleware produces the neutral 503 itself.**
  - `web.Errors.Render` can only return a response it builds itself. A `web.Fail`/`web.Abort` response returned from `Render` "fails to finish", and the kernel falls back to the default rendering of the **original** error (`web/error.go`, `errorResponse`; checked with a throwaway test). So `Render` cannot hand the framework's own 503 error response back, which is the output §3.5 asks for.
  - Instead, `serve` (shared by `Scope` and, in T-17, `ResolveHost`) replaces a `Run` error or a response cause in the unavailable class with `web.Fail(&web.Error{Status: 503, Message: "Service temporarily unavailable."})`: the framework's 503 response with no cause. It renders as JSON, the HTML error page or the Inertia `Error` page like any other error, is identical for every tenant, shows no debug detail, and is not reported (the log line with the tenant and failure kind is AC-22.2, F-001b).
  - The unavailable class (`isUnavailable`): `ErrNoTenantDatabase`, `ErrUnavailable`, `ErrSchemaBehind`, `db.FailureOf` in {`ConnectionFailure`, `MissingDatabase`, `LostConnection`}, and a query on a pool the registry closed (`sql: database is closed`, matched by text because `database/sql` does not export it; DV-3). `tenancy.Job` uses the same function (T-18).
  - Every tenant-bound request passes through `serve`, so no unavailable-class error reaches the kernel from tenant code. `Options.Errors` stays unset.
- **DV-11 (T-16, §4.2): `Scope` has no in-process slug cache.** The tenant and the membership are read in one central query on every request, which is C-15's "at most one central round trip". A cache would delay membership changes (AC-17.7) by its TTL for no measured gain; `Run`'s warm path still costs no registry read in production. `Scope` refuses a non-staff user before any query.
- **DV-12 (T-16, §5): fixture shape.**
  - The handlers are unexported functions in package `fixture` (`indexProbes`, `showProbe`, …), not `fixture/probes` and the other sub-packages: those would import `fixture.Probe` while `fixture.Option` imports them (an import cycle). `NewProbe` and `ProbeChanges` are exported for tests.
  - `Store` creates the probe inside a nested `db.Transaction` (a savepoint), so a unique violation that slips past `model.Unique` leaves the request transaction usable on a real pool before it becomes the `422`.
  - The leaky `Show` (AC-19.2) loads from the oldest registered tenant's database (lowest `tenant_id` with a database row), through `TenantPools.Acquire` on `tenancy.Central`.
  - `tenancytest.Staff` and `ActingAsStaff` were built in T-16, because the request tests need them. `tenancy.CurrentMembership(ctx)` reads the membership `Scope` put into the unit (for ADM-01's `Permit`).

- **DV-13 (T-17, §4.3, §5): identity details.**
  - `Realm` acts only when a user is signed in. Logging out a guest whose session lacks a marker would invalidate every guest session on a tenant host (and with it the CSRF token) on each request.
  - `MarkRealm` returns an error only when the request has no session.
  - The fixture login (`POST /_fixture/login`) validates with `auth.Validate`, then requires the kind the host implies: `end_user` on a tenant host, `staff` on a platform host (ADR-0007 C5, because `FindForLogin` looks up by email only). The platform-host branch lets AC-17.9 prove the realm swap with real sessions in both directions.
  - `ResolveHost` passes `r.Host` to `Lookup` as designed; the fixture lookup strips a port.
  - `tenancytest.EndUser(t, client, tenant, edits...)` creates the account through `factories.User` in the tenant's context (password `password`).

- **DV-14 (T-18, §4.4): dispatcher and job middleware details.**
  - `tenancy.Job` reports an unavailable-class failure (DV-10's `isUnavailable`) as `tenant <id>: tenant database unavailable: <sentinel>`. `ErrNoTenantDatabase` and `ErrSchemaBehind` keep their sentinel; a driver or closed-pool error is replaced by `ErrUnavailable`, because the driver's text names the database and the role, and job errors are stored in `failed_jobs`. Other errors (including `ErrUnknownTenant`) pass through unchanged and follow the job's `JobOptions`.
  - `ID.String()` and `KeyPrefix(id)` (`tenants.<id>.`) are exported, so steps that claim tokens can follow the same prefix rule (§4.5).
  - The fixture's jobs set `RetryFor: time.Hour, MaxErrors: 3` (AGENTS.md checklist).
  - AC-6.7's observations come from a fixture service (`fixture.Observations`, registered with `app.Services`), because the background work outlives the request.

- **DV-15 (T-20, §4.7): `Each` details.**
  - `Each` refuses with `ErrTenantSwitch` when ctx is inside a tenant unit. A fan-out from a tenant could only dispatch for that tenant (D-17), so it is a bug, and failing loudly beats skipping every other tenant one error at a time.
  - Eligibility comes from `models.Tenant.IsScheduleEligible`, so BR-11 has one definition; tenants are visited in ID order.
  - The fixture's `Schedule` registers `TouchEveryTenant` as an hourly `OnOneRunner` `s.Call` (the §4.7 pattern). Tests call `TouchEveryTenant` directly (`scheduling.md#testing`).

- **DV-16 (T-21, §3.1, §8): `AssertIsolated` shape.**
  - `AssertIsolated(t, client, Resource, ...IsolationOption)`. `Resource` has `Table`, `Also` (string literals, read by the T-30 coverage gate), `Create func(ctx) (int64, error)`, the URL patterns `Index`, `Show`, `Update`, `Destroy` (with `{tenant}` = slug and `{id}`) and `UpdateBody`. All four URLs empty is the database-only form; an empty one skips that check. Without `Between(owner, other)` it creates two tenants. It runs owner→other, then other→owner.
  - HTTP checks run as a staff identity with active memberships in both tenants (`ActingAsStaff`). The list check decodes the JSON body and fails when any object has the owner record's `id`, so it does not depend on the list's shape.
  - Every tenant database numbers rows from 1, so equal IDs are normal. Before creating the owner's record, the helper moves the owner's sequence past the other table's highest ID, and afterwards moves the other's sequence past the new record (`setval(pg_get_serial_sequence(…))`). A record the other tenant can see, list or change by that ID is then a real leak, never a coincidence.
  - Raw checks: `count(*) … where id = ?` in the other tenant; then a `Create`, an `update … set id = id` and a `delete … where id = ?` in the other tenant, after which the owner's whole table (`json_agg` snapshot) must be unchanged.
  - `current_database()` of the two contexts must differ; otherwise the failure names both tenants and the shared database, and that direction stops.

## Spikes superseded by real tests (D-14)
Left in place for the final D-14 cleanup.
- `b3_opened_pool_test.go` (B3): superseded by `TestLeasesCarryTheApplicationsEncrypter` and the logger assertion in `TestNoErrorOrLogLineContainsCredentialsOrTheURL` (`tenancy/pools/pools_test.go`).
- `b9_test_databases_test.go`: `TestB9TenantTestTransactionsMustBeAsCommitted` is superseded by `TestAfterCommitWorkRunsInATenantTestTransaction`. `TestB9ConcurrentRequestsInOneTest` is superseded for units by `TestConcurrentUnitsShareATenantTestTransaction`; the request form comes with T-16/T-22. `TestB9TenantTransactionsAreReachedByEveryEntryPoint` stays until T-16 to T-20 cover each entry point, and `TestB9OutsideStays…` until T-18 (AC-6.7).
- `b2_central_handle_test.go`: the captured-handle mechanism is covered for direct `Run` by `TestCentralReachesTheDatabaseTheUnitWasEnteredFrom` and `TestPlatformCodeReadsTheRegistryWithoutATenant`. The entry-point forms stay until T-16 to T-20. `TestB2NamedCentralConnectionIsOutsideTheTestTransaction` is evidence for D-3 only and is deleted at D-14.
- `b11_background_test.go` and `b9_test_databases_test.go`'s `TestB9OutsideStaysInsideAnAsCommittedTenantTestTransaction` are superseded by AC-6.7 (T-18); `b4_b22_queue_payload_test.go` by `TestTheIDEncodingRefusesNone` and AC-6.3 (the B4 evidence stays for the T-29 job guard). Left for the D-14 cleanup.
- `b5_migrator_test.go` stays until T-24. `b1_session_binding_test.go` was deleted in T-17: AC-17.4 and AC-17.9 cover it through the real `ResolveHost` and `Realm`, and with `Realm` in the web group its stand-in binding no longer matched the real realm check. Its `hostBinding` moved into `b10_stores_test.go`, its last user. The others are untouched.

## Notes for later tasks
- **Roles in CI.**
  - Only T-10 (B7) needs non-superuser roles. Its spike is behind build tag `roles` and needs a superuser `DATABASE_URL` to create the roles. T-31 promotes it into `tests/roles` with `scripts/ci/roles.sql`.
  - All other spikes need only `CREATEDB` for their scratch databases, as `RefreshDatabase` already does. The CI `verify` job's `postgres` superuser covers that.
- **Spike database names** are `<central test database>_<suffix>`, dropped at test cleanup, so parallel test binaries never collide. Spike roles are `<central test database>_<name>`.
- **D-14.** The spike tests stay in `tests/spikes/` as guards of the framework behaviour that the design relies on, until each is promoted into the feature test named in the test plan (T-13 to T-22, T-31) or deleted before review. Pure experiments (two `zz_debug_test.go` diagnostics) were deleted after their results were recorded above.
- **For T-16 to T-23 (wave 2).**
  - Ready: `tenancy.Run`, `FromContext`, `Current`, `Central`, `IsMissingTenant`, `ID`/`None`, the six sentinel errors, `pools.Source`/`Lease`/`Resolve`/`Registry`/`DerivedPassword`, `services.TenantPools`/`TenantMigrations`, `tenancytest` as in DV-9, `fixture.Probe`/`fixture.Table`/`fixture.Migrations`.
  - Not built yet: `tenancytest.Staff`, `EndUser`, `ActingAsStaff` (T-17), `AssertIsolated` (T-21), the `fixture.Option` with routes, handlers, job, listener, workflow and command (T-16 onward), `tenancy.EnsureNotProduction` (T-26; `NewTenant` checks `APP_ENV` inline until then).
  - `RenderError` (T-16) and `tenancy.Job` (T-18) should classify a query on a pool the registry has closed (`sql: database is closed`) as `ErrUnavailable`, as DV-3 asks. `Acquire` itself already returns `ErrUnavailable` for every open or ping failure.
  - In transaction mode each unit entered from outside a tenant is its own `db.Concurrent` branch. A `Scope` request transaction is a savepoint on the tenant test transaction, so concurrent requests take turns (DV-2, DV-6).
  - `models.Users.FindForLogin` looks up by email only. Centrally, an operator and a staff identity may share an email (per-kind uniqueness), so the login flows (ADM-01, COR-03) must pass the expected kind, as ADR-0007 C5 already plans.
  - `go test ./...` now builds four tenant test databases per test binary that uses `tenancytest` (`<central test database>_t1` … `_t4`), about 0.5 s on the first run, then reused. A warm `NewTenant` takes about 10 ms.
- **Time.** The ten spikes took about 1.5 hours of agent time, against the plan's estimate of about 5.5 developer-days.

## Verification
Summary of the last `scripts/verify.sh` run (after T-15):
```
scripts/verify.sh (full: Go and frontend), 2026-12-03, exit 0, 10 s
==> gofmt / go vet / go build        ok
==> go test
ok   app/tenancy          0.300s
ok   app/tenancy/pools    0.552s
ok   app/tests/feature    1.397s
ok   app/tests/spikes     4.552s
==> frontend types / lint/format / build   ok
All checks passed.

Also run: go test -count=1 -race ./tenancy/... ./tests/feature ./tests/spikes   ok
          go vet -tags roles ./tests/spikes/                                    ok
```

## Handoff to QA
- How to run it / sample data: not yet. The spikes (T-1 to T-10) and wave 1 (T-11 to T-15: registry, tenant set, `tenancy` core, pool registry, `tenancytest`) are done; `go test -race ./tenancy/... ./tests/feature` covers them. `go test -race ./tests/spikes/` and `go test -tags roles ./tests/spikes/ -run B7` (the latter needs a superuser `DATABASE_URL`).
- Risky areas QA should focus on: not yet applicable.
