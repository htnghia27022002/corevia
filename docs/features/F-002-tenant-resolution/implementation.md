---
feature: F-002-tenant-resolution
stage: implementation
status: done             # in-progress | done
owner: developer
architecture: ./architecture.md
updated: 2026-12-04
---

# F-002 — Implementation log

Every task T-1 to T-9 is implemented and tested, and the full `scripts/verify.sh` is green (see Verification). The browser half of AC-7.3 is still a manual check for QA or a human.

## Tasks
| Task | Status | Files | Notes |
|---|---|---|---|
| T-1 | done | `services/platform.go`, `services/services.go`, `bootstrap/app.go` (`register`), `tests/tests.go`, `.env.example`, `tests/feature/platform_domains_test.go` | AC-8.2 (startup refuses, through `laravel.New`, for each case), AC-8.3, settings, address helpers. Existing production-mode tests (`tenants_demo`, `tenants_create`, `tenants_migrate`) now pass valid production domains so the app can start. No assertion changed. |
| T-2 | done | `database/migrations/2026_12_05_100000_…`, `…100100_seed_core_reserved_slugs.go`, `migrations.go`, `central.go`, `models/tenant.go` (`ReservedSlug`), `database/factories/tenant.go`, `tenancy/names.go`, `tests/feature/tenant_names_test.go` | AC-6.6, AC-6.7 (including `purged`, D-12), AC-6.8, AC-6.10 (two tests, see DV-2). |
| T-3 | done | `commands/tenants_create.go`, `commands/tenants_demo.go`, `tests/feature/tenants_create_test.go`, `tests/feature/tenants_demo_test.go` | `tenants:create` goes through `tenancy.CreateTenant`, and a rerun is refused as taken (D-9). `tenants:demo` creates missing slugs through `CreateTenant`. Both print addresses (AC-7.2). The "uppercase slug" case became AC-6.3 (`Admin` → reserved) plus `NewShop` → `newshop`. AC-6.1 to AC-6.5 and AC-7.2 are covered. |
| T-4 | done | `tenancy/hosts.go`, `tenancy/hosts_test.go`, `tenancy/export_test.go` | `Normalize`, `Hosts.Lookup` (BR-3/BR-4 table, `S = P` and `S ≠ P`, IPv4/IPv6, ports, case, trailing dot), TTL cache with negative entries, bounded by `MaxHosts`, registry failures not cached. |
| T-5 | done | `tenancy/http.go` (`ResolveHost`), `bootstrap/app.go`, `tenancy/tenancytest/fixture/routes.go`, `tenancy/tenancytest/tenancytest.go` (`Slug`, `Named`, `StorefrontURL`), `tests/feature/tenancy_identity_test.go`, `tests/feature/local_hosts_test.go` | The real gate runs in every app. The fixture's own gate, `lookupTenantHost` and `TenantHostSuffix` are removed. The F-001 suite is green. No F-001 test depended on a suspended tenant being served on its host. AC-7.4. |
| T-6 | done | `routes/surfaces.go`, `routes/web.go`, `tenancy/http.go` (`Storefront`), `handlers/storefronthome`, `handlers/backofficehome`, `resources/js/pages/{Storefront,BackOffice}/Home.tsx`, fixture routes, `tests/feature/{storefront,backoffice,platform_hosts}_test.go`, `platform_domains_test.go` | `go run . route:list --middleware` output is below. AC-1.1–1.5, AC-1.8, AC-4.1–4.9, AC-5.1–5.3, AC-6.9, AC-8.1. |
| T-7 | done | `resources/views/neutral.html`, `resources/lang/{en,vi}.json`, `resources/resources.go` (`Lang`), `tenancy/neutral.go`, `tenancy/http.go`, `tests/feature/neutral_pages_test.go`, `storefront_test.go` | AC-1.7, AC-2.1–2.7, AC-3.1–3.4, BR-13 (`TestARegistryOutageFailsClosed`), Q-11 (`TestNeutralPagesFollowTheBrowserLanguage`), V-2 (`TestTheGateRunsBeforeTrustedHostsInProduction`). |
| T-8 | done | `tests/feature/storefront_test.go` (`TestAnEndUserSessionStaysOnItsOwnHost`), `tests/feature/freshness_test.go` | AC-1.6, AC-3.5, AC-9.1–9.3. Tests only: the behaviour comes from T-4 to T-7. |
| T-9 | done (manual part pending) | `scripts/setup.sh`, `README.md` ("Local development"; the 127.0.0.1 address is replaced by localhost), `tests/feature/tenants_demo_test.go` | AC-7.1 test. AC-7.3: see V-5. |

Routes (`go run . route:list`, local defaults):
```
GET|HEAD                      /up                                    health check
GET|HEAD  localhost           /                                      welcome.Show
GET|HEAD  admin.localhost     /                                      welcome.Show
GET|HEAD  app.localhost       /                                      welcome.Show
GET|HEAD  api.localhost       /                                      welcome.Show
GET|HEAD  www.localhost       /                                      welcome.Show
GET|HEAD  app.localhost       /t/{tenant}         backoffice.home    backofficehome.Show   (… tenancy.Realm, tenancy.Scope)
GET|HEAD  {tenant}.localhost  /                   storefront.home    storefronthome.Show   (… tenancy.Realm, tenancy.Storefront)
GET|HEAD                      /api/version                           routes.version
ANY                           /{fallback...}                         Closure
```

## Deviations from the design
- **DV-1 (T-1). `LoadPlatform` returns its domain errors and does not record them on `env`.** In `laravel.New`, `prepare` runs `Options.Register` and then `env.Err()`. If the errors were both recorded on `env` and returned from `Register`, every problem would be reported twice. `Register` returns the error, which stops startup (AC-8.2 is tested through `laravel.New`). `services.New` calls `LoadPlatform` again and ignores the error, because `Register` has already refused. `TENANT_HOST_TTL` still goes through `env.Value`, so a bad duration is recorded as usual. The settings struct lives in `services/platform.go` (same package) rather than inline in `services.go`, because of its size.
- **DV-2 (T-2). Second AC-6.10 sub-case.** The design said: "insert inside the same transaction after `CheckName`, then `CreateTenant` maps the unique violation". That cannot reach the mapping: `CreateTenant` re-runs `CheckName`, so a row inserted beforehand is refused by the check, not by the index. `TestTheUniqueIndexSettlesACreationRace` forces a real race instead, on two separate central connections:
  1. A creates in an open transaction.
  2. B passes its check and blocks on the unique index (the test waits until `pg_stat_activity` shows the lock wait).
  3. A commits, and B must get the same `taken` refusal.

  The committed row is deleted at cleanup. The first sub-case (two goroutines with `db.Concurrent` on the test transaction, three names) is as designed.
- **DV-3 (T-2). `NameError`.** `NameCheck.Err()` returns a `*tenancy.NameError` (its text is `Reason`), so callers and tests can read the `Availability` with `errors.As`. `CreateTenant` runs its insert in `db.Transaction` (a savepoint inside a caller's transaction), so a lost race leaves the caller's transaction usable.
- **DV-4 (T-2). Seed timestamps use SQL `now()`.** `date.Now(ctx)` panics in a migration that laraveltest runs without an application scope.
- **DV-5 (T-4). `PlatformLabels` lives in `tenancy/names.go`**, next to the availability check that also uses it, not in `hosts.go`. `Lookup` also skips the registry query for a label outside the subdomain format, since such a slug cannot exist.
- **DV-6 (T-6). Page title on the server.** The handlers set the title with `head.Merge(r, head.Head{Title: tenant.Name})` instead of `<Head title>` in the page. `head.md` says to leave titles to the server when `serverHead` is on (as here), and this puts the title in the first HTML response (§7 accessibility).
- **DV-7 (T-6). `routes.Storefront(route, platform)`** is exported. The fixture registers `/_fixture/to-home` in the very same storefront group (same domain pattern and `tenancy.Storefront`) without duplicating it.
- **DV-8 (T-6). Back-office 404 body comparison.** The Inertia `Error` page embeds the requested URL in its page object, so the HTML bodies of `/t/acme` and `/t/nosuch` differ only by that echoed path. The path is the visitor's own input and not tenant data. The tests therefore:
  - compare HTML bodies with the requested path replaced by a placeholder;
  - compare the JSON 404 bodies byte for byte (AC-4.3, 4.4, 4.5, 4.7, 4.8, 9.2).

  The reviewer should confirm that this reading of "same body" is acceptable.
- **DV-9 (T-3). The `tenants:create` ready line** is now "The tenant is ready." It is printed only when nothing needed migrating, and the addresses follow it. The command's `--name` default is the lowercased slug.

No architectural change was needed, and there are no blockers in the design.

## Verification items (ADR-0011)
- **V-1: confirmed.** From the framework source (`routing/table.go` `dispatch`, `pattern.go` `match`) and pinned by tests:
  - domain groups are tried by ascending parameter count, then routes without a domain, then each matched host's fallback;
  - two `Domain` calls with the same pattern share one host;
  - the router lowercases and drops the port, but not a trailing dot. `ResolveHost` therefore rewrites `r.Host` to the normalised host with its port kept (AC-1.3 test covers `acme.localhost.` and `acme.localhost.:8000`).

  AC-5.2 shows that `app.P` beats `{tenant}.P` when `S = P`, and that a storefront-only path offered to a platform host is refused (404). AC-4.9 shows the fall-through to the fallback.
- **V-2: confirmed.** `Registrar.Middleware` runs before `Options.Middleware` (`package.go`). `Global.Prepend` keeps `ResolveHost` first, and `Registrar.Web` coexists with `Routes.Web`. In production (`TestTheGateRunsBeforeTrustedHostsInProduction`), an unknown host gets the neutral 404, not `TrustHosts`' 400. `app.P` and `www.P` pass the replaced `TrustHosts`. Neutral pages carry no `Set-Cookie`, which shows the gate answers before the session starts. Not proved by a test: `*.S` passing `TrustHosts` in production. `tenancytest` refuses production, so no served tenant exists there; the list is set from the same `platform` value.
- **V-3: confirmed.** `web.RedirectRoute("storefront.home", "tenant", slug)` keeps the request's scheme and port. `acme.localhost:8000` redirects to `http://acme.localhost:8000`, and `X-Forwarded-Host` from an untrusted client is ignored (AC-1.8 test). The generated URL for `/` has an empty path (`http://acme.localhost`), which is equivalent.
- **V-4: confirmed.** `view.Render(r, "neutral", …)` works from global middleware (all neutral-page tests). A render failure would be reported, and the plain message returned with the same status and headers.
- **V-5 / AC-7.3: partly verified; the browser check is pending for QA or a human.**
  - Vite: `laravel-vite-plugin` sets `server.cors.origin` to Vite's `defaultAllowedOrigins`, `/^https?:\/\/(?:(?:[^:]+\.)?localhost|127\.0\.0\.1|\[::1\])(?::\d+)?$/`, so `*.localhost` origins are accepted with no config change.
  - Server side, on this machine (Linux under WSL2): the developer's running `laravel dev` (air rebuilt it from this working tree) answered, through curl's built-in `*.localhost` resolution with no hosts-file edit or DNS:
    - `http://localhost:8000/` → 200 `Welcome`;
    - `http://demo.localhost:8000/` → 200 `Storefront/Home`, title "Demo · Corevia";
    - `http://nosuch.localhost:8000/` → 404 "Page not found";
    - `http://127.0.0.1:8000/` → 404 "Page not found".
  - Not done: opening the printed addresses in Chrome, Edge or Firefox on Linux, macOS and Windows with WSL2, offline, after a fresh clone and `scripts/setup.sh`. The back-office address needs a staff sign-in, which comes with ADM-01 (Q-5).

## QA fixes
- **QA-BUG-1: a host with two trailing dots entered tenant A.**
  - Cause: `ResolveHost` normalised `r.Host` (dropping one trailing dot) and wrote it back, and `Lookup` then normalised that value again. `acme.localhost..` became `acme.localhost` for the lookup but `acme.localhost.` for the router, so the visitor got the framework 404 inside A's context.
  - Fix:
    - `ResolveHost` normalises the raw host once for the router and passes the raw host to `Lookup`.
    - `Lookup` normalises it once, the same way, and answers `ErrUnknownTenant` for a host that is still not canonical (`isCanonical`: a second normalisation would change it, or it has an empty or leading label).
    - The lookup and the router always see the same single normalisation.
  - Tests:
    - `TestQAAHostWithTwoTrailingDotsIsUnknown` (QA's test, unchanged) passes;
    - `tenancy/hosts_test.go` gains the cases `acme.S..`, `acme.S..:8000`, `acme..S`, `.acme.S`, `app.P..`, and a `Normalize` case showing one pass drops one dot.
  - QA's change to `waitForLockWait` and `tests/feature/tenant_resolution_qa_test.go` are kept as they are.

## Verification
Last full `scripts/verify.sh` run (2026-12-04, after the QA-BUG-1 fix). The `psql` client is not installed on the host, so the isolation-roles step ran through a local, uncommitted `psql` shim that forwards to the PostgreSQL 16 container. The repo was not changed for this.
```
==> gofmt                ok
==> go vet               ok
==> go build             ok
==> isolation guards     ok   app/tests/architecture
==> go test              ok   app/tenancy, app/tenancy/pools, app/tests/architecture, app/tests/feature (13.1s)
==> isolation roles      ok   app/tests/roles
==> frontend types       ok
==> frontend lint/format ok   16 files formatted; no warnings, lint or type errors
==> frontend build       ok
All checks passed.
```
An earlier run stopped at "frontend lint/format" on the untracked `pnpm-workspace.yaml`, which predates this feature. It was reformatted with `npm run check:fix` (indentation only) before the passing run.

## Handoff to QA
- **How to run it:**
  1. `scripts/setup.sh` (migrates, creates the demo tenants, prints their addresses).
  2. `laravel dev`.
  3. Open:
     - http://localhost:8000 (Welcome);
     - http://demo.localhost:8000 (Demo storefront);
     - http://nosuch.localhost:8000 (neutral 404).
  4. `go run . tenants:create --slug acme --name "Acme Shop"` creates another tenant and prints its addresses. `--slug admin`, `--slug signup`, `--slug Admin`, `--slug ac_me` and a rerun of `acme` are refused.
  5. To see the neutral 503, set a tenant's `core_tenants.status` to `suspended` and wait up to 60 s (host cache TTL).
- **Risky areas:**
  - Any route registered without a domain answers on every host, tenant hosts included. Only the fallback, `/api/*` and test fixtures are like that. The ADR's follow-up route guard is not built yet.
  - `S = P` (local default): storefront routes can be offered to platform hosts, and `tenancy.Storefront` refuses them.
  - Freshness is per process (30 s host cache plus the registry TTL). Several app instances can disagree for up to 60 s.
  - Neutral-page copy, especially the Vietnamese strings, needs product-owner confirmation (requirements §8).
  - The back office cannot be reached in a browser until ADM-01 provides sign-in. It is covered by feature tests only (Q-5).
  - Static files under `public/` on an unknown host also get the neutral 404, because the gate runs before routing.
