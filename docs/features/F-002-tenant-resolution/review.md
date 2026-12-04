---
feature: F-002-tenant-resolution
stage: review
status: approved          # pending | approved | changes-requested
owner: code-reviewer
base: HEAD (5455bf2) + uncommitted working tree
updated: 2026-12-04
---

# F-002 — Code review

## Summary
COR-02 installs the real host gate. `services.LoadPlatform` reads and validates the two domains, and production refuses invalid values. `tenancy.Hosts` classifies hosts and looks subdomains up by registry slug, with a bounded TTL cache. `ResolveHost`, now prepended to the global middleware, answers unknown and closed hosts with the Core-built neutral 404/503 pages. Routes are split into surface groups (`routes.Surfaces`) registered from `Options.Register`, with `tenancy.Storefront` guarding the `{tenant}.S` group. A central `core_reserved_slugs` table and the shared `tenancy.CheckName` / `CreateTenant` check feed `tenants:create` and `tenants:demo`.

The change matches `architecture.md` and ADR-0011. Deviations DV-1 to DV-9 are all logged in `implementation.md`, and none changes the approved design. `implementation.md` records a green full `scripts/verify.sh` (2026-12-04). I re-ran `go vet ./...` and the host, back-office, platform, neutral-page, storefront and race tests, and all are green.

Scope reviewed: `git diff HEAD` plus the untracked feature files. Excluded as local tooling: `pnpm-lock.yaml`, `pnpm-workspace.yaml`, the `.claude/settings.local.json` line in `.gitignore`.

### Rulings on the developer's questions

1. **DV-8: back-office 404 HTML differs only by the echoed path. Accepted.** It satisfies AC-4.3, AC-4.7 and BR-5. The requirement exists so that a visitor cannot tell "no membership" or "not enterable" from "unknown". The only difference is the URL the visitor typed, and Inertia's `Error` page echoes it the same way for every tenant state. Comparing `/t/acme` with `/t/nosuch` therefore reveals nothing the requester did not supply. BR-6 and AC-2.2 already define "same body" as "ignoring per-request values", and AC-4.7 explicitly allows targets that differ only by the requested path. The JSON 404s are byte-identical, and `assertLooksUnknown` (`tests/feature/backoffice_test.go:25`) checks both forms in every AC-4.x case. ADM-01 should keep this helper when it adds `auth.Authenticate`.
2. **DV-2: the second AC-6.10 test is now a real two-connection race. Accepted, and stronger than the design.** The designed sub-case could not reach the mapping, because `CreateTenant` re-runs `CheckName` first (`tenancy/names.go:86`), so a pre-inserted row is refused by the check. `TestTheUniqueIndexSettlesACreationRace` does reach `db.IsUniqueViolation` → `taken` (`tenancy/names.go:97`): B passes the check on its own connection and blocks on the index until A commits. One robustness note is finding #2.
3. **V-2 gap: no test shows `*.S` passing `TrustHosts` in production. Not blocking.** The framework source settles it:
   - `middleware/hosts.go:34` compares `r.Hostname()`, which has no port;
   - `trusts` (`hosts.go:49-56`) maps `*.<S>` to `isSubdomain(host, S)`;
   - the list is built from the same `platform` value that `Hosts` uses (`bootstrap/app.go:85`);
   - `ResolveHost` has already normalised the host.

   The gap can be closed cheaply (finding #1).

**Other deviations:**
- DV-1: `Register` returns the error, and `services.New` ignores it. Accepted.
- DV-3: `NameError` and the savepoint around the insert. Accepted. The savepoint is what keeps a caller's transaction usable after a lost race.
- DV-4: `now()` in the seed. Accepted.
- DV-5: `PlatformLabels` is in `names.go`, and `Lookup` skips the query for an invalid label. Accepted.
- DV-6: `head.Merge` for the title, per `head.md`. Accepted.
- DV-7: exported `routes.Storefront`. Accepted.
- DV-9: the ready line. Accepted.

AC-7.3 (browser check) is still a manual item for QA.

## Findings
| # | Severity (critical/major/minor) | Location (file:line) | Issue | Suggested fix | Category (rules/correctness/security/performance) |
|---|---|---|---|---|---|
| 1 | minor | `tests/feature/neutral_pages_test.go:265` (`TestTheGateRunsBeforeTrustedHostsInProduction`) | V-2 is only half proven. No production-mode request on a served storefront host reaches `TrustHosts`, so a regression in the `"*." + platform.StorefrontDomain` entry (`bootstrap/app.go:85`) would return `400` on every production storefront without failing a test. Source reading shows the current code is correct. | Without `tenancytest`, swap `services.From(client.Context()).TenantPools` for a fake `pools.Source` (as `countingSource` does in `platform_hosts_test.go:187`). Its `Acquire` returns a `Lease` on the test's central connection with an active `models.Tenant{Slug: "acme"}`. Then assert that `http://acme.shops.example/` is not `400` (it reaches the storefront route). | correctness |
| 2 | minor | `tests/feature/tenant_names_test.go:259` (`waitForLockWait`) | The poll counts any session in the central database waiting on a lock, not B's connection specifically. If another session (for example a concurrently running package) is lock-waiting, A commits before B reaches its insert. B is then refused by `CheckName` instead of the unique index, and the test still passes without exercising the path it exists for. | Before starting the goroutine, read `select pg_backend_pid()` on `second` (its pool has `MaxConnections: 1`). Then poll `pg_stat_activity where pid = ? and wait_event_type = 'Lock'`. | correctness |

No critical or major issues. I also checked the rules (English-only, central allow-list, migration registration, handler verbs, no `db.Open`/`Central` outside Core), correctness, security and performance.

## What looks good
- **Fail-closed gate.** Platform hosts are checked first (D-5), and nested labels, IP addresses, foreign hosts and the bare `S` never query anything. Registry errors are reported and answer the neutral 503 without being cached (`hosts.go:62`). A database that cannot serve maps to the neutral 503 through the new `unavailable` parameter of `serve`, and `Scope` keeps F-001's response.
- **Host normalisation applied to `r.Host` before routing** (`tenancy/http.go:93`). This lets the router and the lookup see the same host (V-1), and the AC-1.3 tests pin case, port and trailing dot. `X-Forwarded-Host` is applied in the kernel only for trusted proxies (`web/proxy.go:89`), so the gate cannot be bypassed through headers. `tenancy.Storefront` also catches a mismatch between the router and the resolver.
- **Neutral pages.** They are built outside the web group, with no session, script or link. `noindex` and `no-store` are set on both HTML and JSON. The copy comes from English-keyed translation files. A render failure is reported and degrades to plain text with the same status.
- **Availability check.** It runs one central query on unique indexes. The race is settled by the existing `core_tenants_slug_unique`, inside a savepoint. The `slug = lower(slug)` and `reason` check constraints keep the reserved list clean, and both migrations are additive and idempotent.
- **Bounded cache.** The cache has negative entries, is cleared under bursts, and reads the clock through `date.Now`, so `Travel` drives the freshness tests (AC-3.5, AC-9.x).
- **Tests.** The plan in §8 is covered test for test. Several tests prove that no tenant was entered (`countingSource`), and bodies are compared across tenants and hosts, including a production-mode gate test.

## Verdict (round 1)
**APPROVE**: the implementation matches the approved design and ADR-0011, every deviation is logged and sound, and only two minor test-robustness items remain.

---

## Round 2 — after the QA fix loop (2026-12-04)

### Scope
- The QA-BUG-1 fix:
  - `tenancy/http.go:91-110` (`ResolveHost.Handle`);
  - `tenancy/hosts.go:47-88` (`Lookup`, new `isCanonical`);
  - the new cases in `tenancy/hosts_test.go`.
- The QA test changes:
  - `tests/feature/tenant_resolution_qa_test.go` (new);
  - the pid filter in `tests/feature/tenant_names_test.go`.
- The fix is logged in `implementation.md` (QA-BUG-1, line 83), together with a green full `scripts/verify.sh` after the fix.
- I re-ran `go vet ./tenancy/... ./tests/...` and `go test ./tenancy/ ./tests/feature -count=1`. Both are green, and `gofmt -l` is clean.

### QA-BUG-1 fix: correct
Root cause: `ResolveHost` normalised `r.Host` once, and then `Lookup` normalised it a second time. For `acme.localhost..`, the lookup therefore saw `acme.localhost` and entered tenant A. The router saw `acme.localhost.`, so the request fell through to the fallback inside A's context.

The fix applies both remedies QA suggested:
- **One normalisation for both sides.** `ResolveHost` keeps the raw host, rewrites `r.Host = normalizedHost(raw)`, and passes `raw` to `Lookup`. Both the router's host and the lookup key now come from exactly one `Normalize(raw)`.
- **Non-canonical hosts are refused.** `isCanonical` rejects a once-normalised host that a second `Normalize` would still change, such as a second trailing dot. It also rejects empty labels (`..`) and a leading dot. Such a host is answered `ErrUnknownTenant` before the platform check, so it fails closed to the neutral 404 and never enters a tenant or passes as a platform host.

I traced the edge cases. In each, the lookup and the router agree, or the host is unknown:
- one trailing dot, with and without a port (still served, AC-1.3);
- two trailing dots, with and without a port;
- an empty port (`acme.localhost:`);
- stray brackets (`[acme.localhost`, `acme.localhost]`);
- IPv6 with and without a port;
- multiple colons;
- `example.com..` on a platform host (unknown, which is acceptable fail-closed behaviour).

The cache key is the once-normalised host, so a non-canonical host is never cached as a tenant. `ResolveHost` has only one `Lookup` implementation (`Hosts.Lookup`), so passing the raw host is safe.

### Test changes
- **Finding #1 (V-2): resolved.** `TestQAProductionStorefrontHostsPassTrustedHosts` (`tenant_resolution_qa_test.go:335`) serves an active tenant in production. It uses a fake `pools.Source` (`openSource`) that leases the test's central connection, as suggested. The test asserts that `acme.shops.example` and `ACME.shops.example:443` reach `Storefront/Home` through the replaced `TrustHosts`, and that hosts outside the configured domains get the neutral 404.
- **Finding #2 (race test): resolved.** The race test reads B's `pg_backend_pid()` on its one-connection pool before the race (`tenant_names_test.go:211`). `waitForLockWait` now polls `pg_stat_activity where pid = ?` (`:261`), so only B's own lock wait releases the commit.
- **QA suite.** The rest of `tenant_resolution_qa_test.go` is test-only and follows the existing patterns (`countLeases`, `assertNotFoundPage`, `assertSameBody`, `fixture.Option`). It covers:
  - forged `X-Forwarded-Host` and `Forwarded` headers;
  - malformed and look-alike hosts, with no tenant lease taken;
  - two trailing dots (QA-BUG-1);
  - every write method on unknown and closed hosts;
  - a tenant with no database looking suspended;
  - JSON answers for every status;
  - cross-tenant staff (IDOR);
  - an end user whose ID equals a staff member's central ID;
  - staff sessions on tenant hosts;
  - the full BR-7 reserved list;
  - production domain spellings;
  - `/up` on any host.

  I found no false positives or weak assertions that would hide a defect.

### Findings (round 2)
| # | Severity (critical/major/minor) | Location (file:line) | Issue | Suggested fix | Category (rules/correctness/security/performance) |
|---|---|---|---|---|---|
| 1 | — | `tests/feature/neutral_pages_test.go:265` | Round 1 minor (V-2 gap). **Resolved** by `tenant_resolution_qa_test.go:335`. | — | correctness |
| 2 | — | `tests/feature/tenant_names_test.go:259` | Round 1 minor (lock-wait poll not specific to B). **Resolved** by the pid filter (`:211`, `:261`). | — | correctness |

No new issues found. Checked rules, correctness, security and performance for the fix and the new tests.

## Verdict
**APPROVE**: QA-BUG-1 is fixed at its root cause (one normalisation shared by the lookup and the router, and non-canonical hosts refused), both round-1 minor findings are closed, and the full suite is green.
