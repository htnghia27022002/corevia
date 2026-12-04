---
feature: F-002-tenant-resolution
stage: qa
status: passed           # pending | passed | failed
owner: qa-engineer
updated: 2026-12-04
---

# F-002 — QA report

## 1. Verdict
**PASS (round 2, 2026-12-04)**: QA-BUG-1 is fixed and verified, the full `scripts/verify.sh` is green, every Must AC is covered by a passing test, and no defect is open. AC-7.3 is a manual check. Its Linux/WSL2 part is verified, and the other machines and browsers are still pending for a human (§4).

### QA rounds
| Round | Date | Verdict | Notes |
|---|---|---|---|
| 1 | 2026-12-04 | FAIL | QA-BUG-1 (minor) found. Its failing test made `verify.sh` red. |
| 2 | 2026-12-04 | PASS | The developer fixed QA-BUG-1 in `tenancy/http.go` and `tenancy/hosts.go` (`isCanonical`), and code review round 2 approved it. QA re-ran the full gate, added more regression hosts, and re-checked the bug on the live dev server. |

## 2. Acceptance criteria traceability
I read each test's assertions, not just its name. All tests are in `tests/feature/` unless a path says otherwise. "QA" marks a test added in this stage that strengthens the coverage.

| AC | Covering test | Result | Notes |
|---|---|---|---|
| AC-1.1 | `storefront_test.go` `TestTheStorefrontHomeShowsTheTenantOfTheHost` | ✅ | 200, `Storefront/Home`, `tenant.name` "Acme Shop". A guest POST on `acme.S` stores a probe in A's database and none in B's. |
| AC-1.2 | `TestEachTenantHostShowsOnlyItsOwnTenant` | ✅ | Neither body contains the other tenant's name or subdomain. |
| AC-1.3 | `TestHostMatchingIgnoresCasePortAndTrailingDot` | ✅ | `ACME.`, mixed case with a port, one trailing dot. QA: `TestQAOnlyTheStorefrontDomainServesTenantsWhenDomainsDiffer` (`ACME.shops.example:8443`), `TestQAAHostWithTwoTrailingDotsIsUnknown` (one dot with a port still serves; two dots are unknown, QA-BUG-1 fixed). |
| AC-1.4 | `TestTrialAndPastDueTenantsAreServed` | ✅ | Subtests for `trial` and `past_due`. |
| AC-1.5 | `TestNestedLabelsAreNotTenantHosts` | ✅ | Body equals the unknown host's. QA: `TestQAMalformedHostsAreUnknownAndCostNoTenantDatabase` (40 nested labels, no lease). |
| AC-1.6 | `TestAnEndUserSessionStaysOnItsOwnHost` | ✅ | Host-only cookie, guest on `beta.S`, `app.P` and `admin.P`, and the original session is still valid. QA: `TestQAAnEndUserSessionNeverBecomesTheStaffWithTheSameID`, `TestQAAStaffSessionIsAGuestOnTenantHosts`. Browser check: the cookie set on `demo.localhost` is not sent to `house.localhost` or `app.localhost` (§4). |
| AC-1.7 | `TestAnUnavailableTenantDatabaseDoesNotAffectAnother` | ✅ | Committed mode. `unreachable` and `behind` subtests, 5 concurrent pairs each. |
| AC-1.8 | `TestStorefrontRedirectsStayOnTheTenantHost` | ✅ | `X-Forwarded-Host: evil.example` is ignored, and the port is kept. QA: `TestQAForgedForwardedHostsNeverPickATenant`. |
| AC-2.1 | `neutral_pages_test.go` `TestAnUnknownSubdomainGetsTheNeutralNotFoundPage` | ✅ | |
| AC-2.2 | `TestTheNeutralNotFoundPageIsIdenticalForEveryUnknownHost` | ✅ | Bodies are byte-equal and contain no subdomain, tenant name, host or database name. |
| AC-2.3 | `TestForeignHostsAndIPAddressesGetTheNeutralNotFoundPage` | ✅ | `evil.example`, IPv4 and IPv6, with and without a port. Zero leases. QA: forged forwarded hosts and malformed hosts. |
| AC-2.4 | `TestAPurgedTenantLooksUnknown` | ✅ | QA: JSON form in `TestQAJSONClientsGetTheSameNeutralAnswerForEveryStatus`. |
| AC-2.5 | `TestPendingTenantsLookUnknown` | ✅ | Three statuses. QA: JSON form. |
| AC-2.6 | `TestTheNeutralNotFoundAnswersJSONClients` | ✅ | Exact JSON `{"message": …}`. |
| AC-2.7 | `TestNeutralPagesAreNotIndexed` | ✅ | `X-Robots-Tag` and `<meta name="robots">` on both pages. JSON answers carry the header (QA). |
| AC-3.1 | `TestASuspendedTenantGetsTheNeutralUnavailablePage` | ✅ | 503, no tenant detail, zero leases. |
| AC-3.2 | `TestProvisioningAndCancelledTenantsAreUnavailable` | ✅ | |
| AC-3.3 | `TestSuspensionAndOutageLookTheSame` | ✅ | QA: `TestQAATenantWithoutADatabaseLooksSuspended` (missing database, BR-4). |
| AC-3.4 | `TestASuspendedTenantWritesNothing` | ✅ | QA: `TestQAWritesOnUnknownAndClosedHostsGetTheNeutralPage` covers PUT, PATCH and DELETE, and unknown hosts (no 419). |
| AC-3.5 | `freshness_test.go` `TestAReactivatedTenantIsServedAgain` | ✅ | `Travel(61s)`. |
| AC-4.1 | `backoffice_test.go` `TestStaffEnterTheBackOfficeOfTheirTenant` | ✅ | A probe is stored in A's database only. QA: `TestQAAStaffSessionIsAGuestOnTenantHosts` enters through a real session login rather than `ActingAs`. |
| AC-4.2 | `TestStaffOfTwoTenantsSeeEachTenantOnItsOwnPath` | ✅ | |
| AC-4.3 | `TestStaffWithoutAMembershipGetTheSame404AsAnUnknownTenant` | ✅ | HTML equal apart from the echoed path (DV-8, accepted in review); JSON byte-equal. QA: `TestQAStaffOfAnotherTenantGetTheUnknownTenant404` (member of B only). |
| AC-4.4 | `TestInvitedAndDeactivatedMembershipsLookUnknown` | ✅ | |
| AC-4.5 | `TestTenantsThatCannotBeEnteredLookUnknown` | ✅ | Five statuses. |
| AC-4.6 | `TestOpenSuspendedAndCancelledTenantsAreEntered` | ✅ | Four statuses. |
| AC-4.7 | `TestGuestsGetTheSameResponseForAnyTenant` | ✅ | Browser: `/t/demo` and `/t/nosuch` both 404 with the same title (§4). |
| AC-4.8 | `TestOperatorsNeverEnterABackOffice` | ✅ | The operator still has active membership rows, which is the adversarial case. |
| AC-4.9 | `TestTheBackOfficeIsOnlyOnTheBackOfficeHost` | ✅ | `acme.S`, `admin.P`, `P`, `www.P`. |
| AC-5.1 | `platform_hosts_test.go` `TestPlatformHostsNeverResolveATenant` | ✅ | Welcome at `/`, framework 404 elsewhere, zero leases, even with a `www` registry row. |
| AC-5.2 | `TestPlatformHostsWinWhenBothDomainsAreEqual` | ✅ | |
| AC-5.3 | `TestPlatformNamesAreNeverStorefrontHosts` | ✅ | QA: `app.shops.example` with `S ≠ P`. |
| AC-6.1 | `tenants_create_test.go` `TestTheCreateCommandRefusesPlatformHostNames` | ✅ | Non-zero exit, "reserved", no `core_tenants` or `core_tenant_databases` row. |
| AC-6.2 | `TestTheCreateCommandRefusesReservedWords` | ✅ | QA: `TestQAEveryWordOfTheStartingListIsReserved` checks the whole BR-7 list in both cases, and that `demo` and `house` stay available. |
| AC-6.3 | `TestTheCreateCommandRefusesReservedNamesInAnyCase` | ✅ | |
| AC-6.4 | `TestTheCreateCommandExplainsTheNameFormat` | ✅ | Underscore, leading and trailing hyphen, 64 characters, `xn--`. |
| AC-6.5 | `TestTheCreateCommandRefusesATakenName` | ✅ | `updated_at` unchanged. |
| AC-6.6 | `tenant_names_test.go` `TestTheAvailabilityCheckAnswersEachOutcome` | ✅ | Row counts unchanged. |
| AC-6.7 | `TestAPendingRegistryRowHoldsItsName` | ✅ | Also `purged` (D-12). |
| AC-6.8 | `TestANewReservedWordBlocksCreation` | ✅ | QA: `TestQATheCreateCommandRefusesAWordAddedToTheList` runs it end to end through the command (`LaunchPad`). |
| AC-6.9 | `storefront_test.go` `TestASubdomainReservedLaterStillResolves` | ✅ | |
| AC-6.10 | `TestConcurrentCreationsOfOneNameStoreExactlyOne`, `TestTheUniqueIndexSettlesACreationRace` | ✅ | QA hardened the second test (review finding #2): the lock-wait poll now filters on the second connection's backend pid. |
| AC-7.1 | `tenants_demo_test.go` `TestTheDemoStorefrontAnswersOnItsLocalHost` | ✅ | True local defaults, real databases. |
| AC-7.2 | `TestTheDemoCommandPrintsEachTenantsAddresses`, `TestTheCreateCommandPrintsTheTenantAddresses` | ✅ | |
| AC-7.3 | Manual (§4) | ⚠️ partial | Verified on Linux (WSL2, Debian 12) with Chromium 147 and no hosts-file entry. Pending for a human: macOS, Windows with WSL2 opened from a Windows browser, Firefox and Edge, offline, and a fresh clone plus `scripts/setup.sh`. |
| AC-7.4 | `local_hosts_test.go` `TestTestTenantsResolveByHostWithoutDNS` | ✅ | |
| AC-8.1 | `platform_domains_test.go` `TestConfiguredDomainsServeTheStorefrontAndTheBackOffice` | ✅ | QA: `TestQAOnlyTheStorefrontDomainServesTenantsWhenDomainsDiffer`. |
| AC-8.2 | `TestProductionRefusesToStartWithoutValidDomains` | ✅ | Through `laravel.New`. QA: `TestQAProductionRefusesLocalAndMalformedDomains` (`LocalHost.`, `acme.LOCALHOST`, IPv6, wildcard, path, blank, empty label). |
| AC-8.3 | `TestNonProductionDefaultsToTheLocalDomains` | ✅ | A unit test on `LoadPlatform`. The startup half is shown by every `tests.New` application, which leaves `STOREFRONT_DOMAIN` unset, and by AC-7.1. |
| AC-9.1 (Should) | `freshness_test.go` `TestASuspensionTakesEffectWithinAMinute` | ✅ | |
| AC-9.2 (Should) | `TestLosingTheRightToEnterTakesEffectWithinAMinute` | ✅ | |
| AC-9.3 (Should) | `TestANewTenantIsReachableWithinAMinute` | ✅ | |

## 3. Additional tests (written by QA)
New file: `tests/feature/tenant_resolution_qa_test.go`. One existing test was changed: `tests/feature/tenant_names_test.go` (`waitForLockWait`).

| Test | Purpose (edge case, authorization, validation…) | Result |
|---|---|---|
| `TestQAForgedForwardedHostsNeverPickATenant` | Security: `X-Forwarded-Host` and `Forwarded: host=` naming `acme` on foreign, unknown and IP hosts give the neutral 404 with zero leases. On `acme.S`, a forwarded `beta` host does not switch tenants. | ✅ |
| `TestQAMalformedHostsAreUnknownAndCostNoTenantDatabase` | Edge: `acme..S`, leading and trailing hyphen, `xn--`, underscore, no dot, a reversed host, a 64-character label, 40 nested labels. Each gives a byte-equal neutral 404 with zero leases (NFR "unknown hosts touch no tenant database"). | ✅ |
| `TestQAAHostWithTwoTrailingDotsIsUnknown` | QA-BUG-1 regression. Unclean hosts give the byte-equal neutral 404 with zero leases: `acme.S..` (with a port, uppercase, three dots), `.acme.S`, and the platform hosts `app.P..`, `P..` and `www.P..:8000`. The round-2 cases are the uppercase, three-dot, leading-dot and platform-host ones. One trailing dot still serves (`ACME.S.:8000` storefront, `app.P.` Welcome). | ✅ (round 1 ❌, round 2 ✅) |
| `TestQAOnlyTheStorefrontDomainServesTenantsWhenDomainsDiffer` | With `S ≠ P`, `acme.P`, the bare `S`, `acme.S.P`, `acme.localhost` and `app.S` are unknown, and `ACME.S:8443` is served. | ✅ |
| `TestQAWritesOnUnknownAndClosedHostsGetTheNeutralPage` | State and CSRF: POST, PUT, PATCH and DELETE on an unknown host (404) and a suspended host (503) give the neutral page, never a 419 or a session cookie. No probe is written to A. | ✅ |
| `TestQAATenantWithoutADatabaseLooksSuspended` | BR-4: a missing tenant database gives a page identical to a suspension, in HTML and JSON. | ✅ |
| `TestQAJSONClientsGetTheSameNeutralAnswerForEveryStatus` | AC-2.4/2.5/3.2 in JSON: purged and pending answer like an unknown host, and provisioning and cancelled like a suspension. No slug or name, `noindex`, no cookie. | ✅ |
| `TestQAStaffOfAnotherTenantGetTheUnknownTenant404` | Authorization (IDOR): staff of B on `/t/acme` get the unknown-tenant 404, while `/t/beta` opens. | ✅ |
| `TestQAAnEndUserSessionNeverBecomesTheStaffWithTheSameID` | Authorization: an end user of A whose tenant-database ID equals a staff member's central ID signs in on `acme.S`. The replayed session on `app.P` gets 404 on `/t/acme` and is a guest; it never runs as that staff member. | ✅ |
| `TestQAAStaffSessionIsAGuestOnTenantHosts` | BR-12 in reverse: a staff login on `app.P` sets a host-only cookie and enters `/t/acme` through a real session. The same session replayed on `acme.S` is a guest. | ✅ |
| `TestQAEveryWordOfTheStartingListIsReserved` | Validation: all 40 BR-7 words are reserved in lower and upper case, and `demo` and `house` are available. | ✅ |
| `TestQATheCreateCommandRefusesAWordAddedToTheList` | AC-6.8 end to end: a data-only reserved word refuses `tenants:create --slug LaunchPad`, leaving no rows. | ✅ |
| `TestQAProductionRefusesLocalAndMalformedDomains` | Validation (AC-8.2): other spellings of the local default and malformed values are refused, and the error names the setting. | ✅ |
| `TestQAProductionStorefrontHostsPassTrustedHosts` | Review finding #1 (V-2): in production, with a fake `pools.Source` on the central test connection, `acme.shops.example` (also uppercase with port 443) passes the replaced `TrustHosts` and renders `Storefront/Home`. `acme.P` and a look-alike host give the neutral 404, not a 400. | ✅ |
| `TestQATheHealthCheckAnswersOnAnyHost` | Deployment: `/up` answers 200 on an IP address (a load-balancer probe), on an unknown subdomain and on `P`. `/` on the IP address still gets the neutral 404. | ✅ |
| `TestTheUniqueIndexSettlesACreationRace` (changed) | Review finding #2: the test reads `pg_backend_pid()` of the single-connection pool and waits for that pid's lock wait. Another session's lock can no longer release the race early. It passed 3 runs in a row with `-count=3`. | ✅ |

## 4. Manual / browser checks
Run against the developer's running `laravel dev` server (air plus Vite) on `localhost:8000`, using Playwright 1.56 with the installed Chromium 147 (Chrome for Testing), deviceScaleFactor 1. The dev database was only read: no migration, seed or status change. The 503 page was not exercised in the browser, because that would mean suspending a dev tenant. It is covered by feature tests.

| Scenario | Result | Evidence (screenshot / log) |
|---|---|---|
| `http://localhost:8000/` (platform apex) | ✅ 200, title "Corevia", Welcome, no console errors | `platform-welcome.png` |
| `http://admin.localhost:8000/` | ✅ 200 Welcome, no console errors | `admin-welcome.png` |
| `http://demo.localhost:8000/` at 1280 px | ✅ 200, title "Demo · Corevia", one `<h1>` "Demo", Vite assets load cross-origin, no console errors | `demo-storefront.png` |
| `http://demo.localhost:8000/` at 320 px | ✅ readable, no horizontal overflow | `demo-storefront-320.png` |
| `http://house.localhost:8000/` | ✅ 200, "House" | `house-storefront.png` |
| `http://nosuch.localhost:8000/` at 1280 and 320 px | ✅ 404 neutral page, "Page not found", no cookies, no overflow. The only console errors are the expected 404 of the document and of `/favicon.ico`. | `unknown-neutral-404*.png` |
| `http://nosuch.localhost:8000/` with browser locale `vi-VN` | ✅ "Không tìm thấy trang" | `unknown-neutral-404-vi.png` |
| `http://127.0.0.1:8000/` | ✅ neutral 404 | `ip-neutral-404.png` |
| `http://app.localhost:8000/t/demo` and `/t/nosuch` as a guest | ✅ both 404 with the title "Not Found · Corevia" | `backoffice-guest*.png` |
| Session cookie isolation | ✅ The cookies set on `demo.localhost` are host-only: none is sent to `house.localhost` or `app.localhost`. | script output |
| Repro of QA-BUG-1 on the live server: `curl -H 'Host: demo.localhost..' http://127.0.0.1:8000/` | Round 1 ❌: a 404 framework page with `Set-Cookie: corevia_session…` and no `X-Robots-Tag`. Round 2 ✅: air rebuilt the binary after the fix. `demo.localhost..`, `DEMO.localhost..:8000`, `demo.localhost...`, `.demo.localhost`, `app.localhost..` and `localhost..` now all give the neutral 404 (`X-Robots-Tag: noindex`, no cookie). `demo.localhost.`, `demo.localhost.:8000` and `app.localhost.` still answer 200. | curl log |
| AC-7.3 on Linux (WSL2, Debian 12) | ✅ partial. `/etc/hosts` has no tenant entry, and Chromium opens `demo.localhost:8000` with no DNS record. The host's resolver also maps `demo.localhost` to `::1` by itself. | `/etc/hosts`, `getent` |
| AC-7.3 on macOS, on Windows with WSL2 (Windows-side browser), in Firefox and Edge, offline, after a fresh clone and `scripts/setup.sh` | ⏳ pending, for a human | — |
| Back office in a browser | ⏳ waits for ADM-01 sign-in (Q-5) | — |

The screenshots are in the QA session's scratchpad (`…/scratchpad/smoke/`), which is not committed. The observed values are recorded above.

## 5. Defects
| ID | Severity (blocker/major/minor) | Description & repro steps | Related AC | Status |
|---|---|---|---|---|
| QA-BUG-1 | minor | **A host with two trailing dots enters the tenant and gets a non-neutral page.** `ResolveHost` rewrites `r.Host` with `Normalize` (one trailing dot removed, giving `acme.localhost.`). It then calls `Lookup`, which normalises again, so the lookup sees `acme.localhost` and enters tenant A. The router still sees `acme.localhost.`, which matches no storefront route, so the request falls to the framework fallback inside A's context. The answer is the Inertia `Error` 404, with session and XSRF cookies, no `noindex`, and the request URL echoed. Domain-less routes such as `/api/*` would also run in A's context on that host. No other tenant is reached, and nothing about a non-open tenant is revealed, hence minor. **Repro:** `curl -i -H 'Host: demo.localhost..' http://127.0.0.1:8000/` gives a 404 framework page with `Set-Cookie`, while `nosuch.localhost..` gives the neutral page. Failing test: `TestQAAHostWithTwoTrailingDotsIsUnknown` (one tenant lease, wrong page). **Suggested fix:** make the router and the lookup see the same host. Either pass the original host to `Lookup` and rewrite `r.Host` from the same single normalisation, or make `Normalize` idempotent by refusing or keeping a host that still ends with a dot after one trim (then it is unknown). | AC-2.3, BR-3, BR-6, §7 security ("forged host values") | closed (fixed, verified in round 2). `ResolveHost` now normalises the raw host once for both the router and the lookup, and `Lookup` treats a host that is not canonical after one normalisation as unknown. Verified by `TestQAAHostWithTwoTrailingDotsIsUnknown`, the new cases in `tenancy/hosts_test.go`, and the live-server curl check. |

Observations (not defects):
- `TENANT_HOST_TTL` has no upper bound. A value above about 30 s would silently break BR-11's 60-second freshness. Consider refusing values above the BR-11 budget.
- The Welcome page on the platform hosts has no `<h1>`. This predates F-002 and is replaced by COR-03, ADM-01 and COR-25.

## 6. Quality gate
- [x] `scripts/verify.sh` is green. In round 2 (2026-12-04, with the `psql` shim on `PATH`), the full run printed "All checks passed." Every step passed: gofmt, go vet, go build, isolation guards, go test (`app/tenancy`, `app/tenancy/pools`, `app/tests/architecture`, `app/tests/feature`), isolation roles (`app/tests/roles`), frontend types, frontend lint/format (16 files, no warnings) and frontend build. In round 1 the gate was red at go test on the QA-BUG-1 test.
- [x] Every Must AC has a passing test. AC-7.3 is a manual check, partly done (§4).
- [x] No open blocker or major defects. No defect is open at all: QA-BUG-1 is closed.
