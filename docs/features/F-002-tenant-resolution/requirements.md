---
feature: F-002-tenant-resolution
title: Tenant resolution through the central registry, with reserved host names
stage: requirements
status: approved         # draft | approved
owner: business-analyst
updated: 2026-12-03
---

# F-002 Tenant resolution — Requirements

Catalogue item **COR-02** (Must, MVP, milestone M1, second in the delivery order after COR-01). Depends on COR-01 (F-001, delivered as F-001a), Q28 (platform domain) and Q33 (identity, answered: D17). Constraints: ADR-0004 §3 (tenant resolution, still valid: host layout, trusted hosts, host-only cookies, 404-not-403), ADR-0007 (control plane on `admin.`, domain map, reserved subdomains, lifecycle states §5.2), ADR-0008 (central registry, tenant databases, fail closed), and `docs/architecture/state-machines.md` §1.1 (what each lifecycle state means for each surface).

These requirements describe what a visitor, a staff member, an operator and a developer observe. How hosts are matched, cached and configured is the architect's decision.

## 1. Context & goals

- **Problem to solve.**
  - Every request to the platform must end up in exactly one tenant's context, or in none. Today nothing does that for real traffic. F-001a built the tenant context and two entry points for it (back-office routes under `/t/{tenant}` with a membership check, and a host-based entry point for storefronts that waits for "its domain lookup"), but no application route uses them. `routes/web.go` serves only the Welcome page at `/` and a `404` fallback, on every host. There is no host-to-tenant lookup, no reserved-name rule, and no defined answer for a host that belongs to no open tenant.
  - Visitors must never learn anything about other tenants. A suspended, cancelled, half-created or unknown shop must not show another tenant's content, a debug page, a tenant name or an internal detail.
  - The platform's own hosts (`admin.`, `app.`, `api.`, `www.`) and words we will need later (`signup`, `mail`, `status`…) must never be taken by a tenant. Provisioning (COR-05) needs this rule now, and the self-service subdomain picker (SIGN-05) will reuse it later.
  - Developers and agents must be able to open a tenant's storefront and back office on their own machine, or every later feature (storefront, CMS, Learning) will be built and checked on a single host only.
- **Business goals and success metrics.**
  - 100 % of requests on a tenant host run in that tenant's context or get a neutral page. Zero requests run in another tenant's context or in none while showing tenant content (proved by feature tests, including cross-tenant ones).
  - The neutral pages are identical for every tenant (same status and body for the same situation), proved by a test that compares two tenants.
  - 0 tenants can be created with a reserved name, through any entry point that exists (today: the `tenants:create` command; later COR-05 and SIGN-05).
  - A developer reaches the local demo tenants' storefront and back office within 5 minutes of a fresh setup, with no per-tenant manual network configuration.
  - Every later feature that serves a storefront or back-office page reuses this resolution, with no feature-specific host handling.

## 2. Scope

**In scope**
- Resolving a **storefront host** (`<tenant subdomain>.<storefront domain>`, which also serves the tenant's learner area) to its tenant through the central registry, and running the request in that tenant's context (US-1).
- The **neutral pages** for hosts that belong to no open tenant: unknown hosts, deleted (purged) tenants, tenants not yet active (`pending_*`, `provisioning`), suspended and cancelled tenants, and tenants whose database cannot serve (US-2, US-3). This also settles the page F-001 Q-13 left to COR-02.
- Resolving the **back office** on the platform's back-office host (`app.<platform domain>/t/<tenant subdomain>`) for staff identities with an active membership in that tenant, and refusing everyone else without revealing whether the tenant exists (US-4).
- Keeping the **platform hosts** (`admin.`, `app.`, `api.`, `www.` and the apex of the platform domain) out of tenant resolution (US-5).
- The **reserved names** rule and the **name availability check** (format, reserved, taken) that the `tenants:create` command uses now, provisioning (COR-05) uses next, and the subdomain picker (SIGN-05) uses later (US-6).
- **Local development**: reaching each local tenant's storefront and back office on a developer machine (US-7).
- **Per-environment domains**: the platform domain and the storefront domain are configuration, with a safe failure in production (US-8).
- **Freshness**: how soon a status change or a new tenant takes effect on its hosts (US-9).
- A **minimal tenant home page** on the storefront host and a **minimal back-office landing page**, each showing only the tenant's display name, so that resolution is observable before the storefront (SF, CMS) and back office (ADM-01) exist *(assumption, Q-4)*.

**Out of scope**
- **Custom domains and their certificates** (adding, verifying, primary domain, redirects): **COR-07**. COR-02 must not prevent a tenant from having more hosts than its subdomain later (BR-2), but adds none.
- The **operator console** on `admin.` and operator sign-in, MFA and sessions: **COR-03**. COR-02 only guarantees that `admin.` never resolves a tenant.
- **Provisioning** (creating tenants and their databases, the single `ProvisionTenant` entry point, changing a tenant's subdomain): **COR-05**. COR-02 provides the availability check it calls.
- **Staff sign-in, invitations, the tenant picker for staff with several memberships, and real back-office pages**: **ADM-01**. COR-02 needs a signed-in staff identity to exercise the back-office path; until ADM-01 ships, that is done by feature tests that sign a staff identity in directly *(assumption, Q-5)*.
- **End-user sign-in** on a storefront (CUS-01).
- **What each status allows inside the back office** (read-only when suspended, owner-only when cancelled, banners): **COR-08** and `state-machines.md` §1.1. COR-02 only decides whether the back office is entered at all.
- **The marketing site on `www.` and the apex redirect** (house tenant's storefront mapped to `www.`): **COR-25** *(assumption, Q-12)*.
- **Public API resolution** from an API credential on `api.`: the public API item (INT-06). COR-02 only keeps `api.` out of host resolution.
- **Impersonation** (operators entering a tenant): COR-13.
- **F-001b items**: tenant-keyed cache, files, broadcasts, search, log and trace context (US-8 to US-13 and US-22 of F-001), including the log line for a refused resolution (F-001 AC-22.2).
- Certificates for the platform and storefront domains themselves (a wildcard certificate for tenant subdomains), DNS records and the edge: deployment work (ADR-0006), not product behaviour.
- Rate limiting of unknown-host traffic and abuse protection of the subdomain picker (SIGN-11).

## 3. Actors

| Actor | Description | Permissions |
|---|---|---|
| Guest | Visitor of a tenant's storefront or learner area who is not signed in | Sees the storefront of an open tenant on its host, or a neutral page |
| End user (customer, learner) | Signed-in account of one tenant (D17), stored in that tenant's database | Same as Guest on its own tenant's host; is a guest on every other host |
| Tenant staff / tenant admin | Platform-level staff identity with memberships in one or more tenants (D17) | Enters a tenant's back office on `app.<platform domain>/t/<subdomain>` only with an active membership in it |
| Platform operator | Operator identity (ADR-0007) | No tenant membership; never enters a tenant's back office through resolution (only through impersonation, COR-13) |
| Developer | Builds and checks features on a local machine or in CI | Runs the local setup, the `tenants:*` commands, and opens local tenant hosts in a browser |

## 4. User stories

| ID | As a… | I want… | So that… | Priority (MoSCoW) |
|---|---|---|---|---|
| US-1 | guest or end user | to reach a tenant's storefront and learner area on the tenant's own subdomain | I see that tenant's shop and only that tenant's content | Must |
| US-2 | guest | a neutral "not found" page when the host belongs to no tenant, a deleted tenant or a tenant that has not opened yet | I am not shown anything that belongs to another tenant, and nobody can learn which shops exist from the page | Must |
| US-3 | guest | a neutral "temporarily unavailable" page when the tenant is suspended, being set up, cancelled, or its data cannot be served | I know to come back later, and I learn nothing about the tenant or the platform's internals | Must |
| US-4 | tenant staff member | to reach my tenant's back office on the platform's back-office address with the tenant selected, only when I have an active membership in it | I work in the right tenant, and nobody without a membership can reach or even detect it | Must |
| US-5 | platform operator | the platform's own hosts to never be treated as a tenant | the console, back office, API and marketing site cannot be hijacked or shadowed by a tenant | Must |
| US-6 | platform operator | a tenant name to be refused when it is reserved, already taken or not a valid subdomain, by one shared check | no tenant can take a platform host or a word we need later, and provisioning and the future subdomain picker give the same answer | Must |
| US-7 | developer | to open each local tenant's storefront and back office in a browser on my machine right after setup | I can build and check multi-tenant behaviour locally without network configuration per tenant | Must |
| US-8 | platform operator | the platform domain and the storefront domain to be per-environment settings, and production to refuse to start without them | staging can use a placeholder domain until Q28's domains are registered, and production can never serve tenants on a wrong or default domain | Must |
| US-9 | platform operator | a status change or a newly opened tenant to take effect on its hosts within a short, known time | a suspension actually stops the storefront promptly, and a new tenant is reachable without a restart | Should |

## 5. Acceptance criteria
Each criterion must be verifiable by a feature test, except where marked *(manual check)*. IDs are unique and are what QA traces against.

Conventions used below:
- `S` is the configured storefront domain and `P` the configured platform domain (US-8). In tests they are test values; they may be equal (BR-3).
- "Tenant A" has the subdomain `acme`, the display name "Acme Shop", a database that is ready and at the current schema, and status `active`, unless stated otherwise. "Tenant B" is the same with `beta` / "Beta Academy".
- "The neutral not-found page" and "the neutral unavailable page" are defined in BR-6.

### US-1 Storefront on the tenant's subdomain
- **AC-1.1** — Given tenant A, When a guest requests `/` on host `acme.S`, Then the response is `200` with the tenant home page, whose props show "Acme Shop", and the request ran in tenant A's context (a value written by the request is stored in tenant A's database).
- **AC-1.2** — Given tenants A and B, When a guest requests `/` on `acme.S` and then on `beta.S`, Then the first page shows only "Acme Shop" and the second only "Beta Academy", and neither response contains the other tenant's name or subdomain.
- **AC-1.3** — Given tenant A, When a guest requests `/` on `ACME.S` (any letter case) or on `acme.S` with an explicit port, Then the response is the same as AC-1.1.
- **AC-1.4** — Given tenant A in status `trial`, and separately in status `past_due`, When a guest requests `/` on `acme.S`, Then the response is `200` with tenant A's home page, as for `active`.
- **AC-1.5** — Given tenant A, When a guest requests `/` on `shop.acme.S` (more than one label in front of `S`), Then the response is the neutral not-found page.
- **AC-1.6** — Given an end user signed in on `acme.S` (session established on tenant A's host), When the same client requests `beta.S`, `app.P` and `admin.P`, Then each of those requests is treated as a guest, and the end user's session on `acme.S` is still valid afterwards.
- **AC-1.7** — Given tenant A whose database is unreachable, or behind the schema the release needs, and tenant B that is healthy, When guests request `/` on `acme.S` and `beta.S` at the same time, Then `acme.S` answers the neutral unavailable page and `beta.S` answers `200` with tenant B's home page (F-001 AC-23.5 and AC-24.5, now through real host resolution).
- **AC-1.8** — Given tenant A, When a request on `acme.S` is answered with a redirect to another path on the storefront, Then the redirect target is on host `acme.S`, never on another host taken from request headers.

### US-2 Neutral not-found page
- **AC-2.1** — Given no tenant has the subdomain `nosuch`, When a guest requests `/` on `nosuch.S`, Then the response is the neutral not-found page with status `404`.
- **AC-2.2** — Given no tenant has the subdomains `nosuch` or `other`, When a guest requests `/` on `nosuch.S` and on `other.S`, Then both responses have the same status and the same body (ignoring per-request values such as tokens), and neither body contains the requested subdomain, any tenant name, any host name or any database name.
- **AC-2.3** — Given hosts that are neither under `S` nor a platform host (for example `evil.example` or a bare IP address), When a guest requests `/` on them, Then each response is the neutral not-found page, and no tenant context is entered.
- **AC-2.4** — Given tenant A in status `purged`, When a guest requests `/` on `acme.S`, Then the response is identical to AC-2.1.
- **AC-2.5** — Given tenant A in status `pending_verification`, `pending_approval` or `pending_payment` (each in turn), When a guest requests `/` on `acme.S`, Then the response is identical to AC-2.1.
- **AC-2.6** — Given a request on `nosuch.S` that asks for JSON, When it is answered, Then the response is `404` with the same neutral message as the page and no tenant detail.
- **AC-2.7** — Given any neutral page response (not-found or unavailable), When it is inspected, Then it tells search engines not to index it.

### US-3 Neutral unavailable page
- **AC-3.1** — Given tenant A in status `suspended`, When a guest requests `/` on `acme.S`, Then the response is the neutral unavailable page with status `503`, and it does not contain "Acme Shop", `acme` or any other tenant detail.
- **AC-3.2** — Given tenant A in status `provisioning`, and separately in status `cancelled`, When a guest requests `/` on `acme.S`, Then the response is identical to AC-3.1 *(assumption for `cancelled`, Q-1)*.
- **AC-3.3** — Given tenant A suspended and tenant B whose database is unreachable, When guests request `/` on `acme.S` and `beta.S`, Then both responses have the same status and the same body, so a visitor cannot tell a suspension from an outage.
- **AC-3.4** — Given tenant A suspended, When a guest sends a `POST` to any path on `acme.S`, Then the response is the neutral unavailable page and nothing is written to tenant A's database.
- **AC-3.5** — Given tenant A suspended, When it is reactivated (status back to `active`) and the freshness window of BR-11 has passed, Then a guest request to `/` on `acme.S` answers `200` with tenant A's home page.

### US-4 Back office with the tenant selected
- **AC-4.1** — Given staff identity S1 with an active membership in tenant A, When S1 requests `/t/acme` on host `app.P`, Then the response is `200` with the back-office landing page, whose props show "Acme Shop", and the request ran in tenant A's context.
- **AC-4.2** — Given S1 with active memberships in tenants A and B, When S1 requests `/t/acme` and then `/t/beta` on `app.P` in the same session, Then each page shows only its own tenant's name.
- **AC-4.3** — Given staff identity S2 with no membership in tenant A, When S2 requests `/t/acme` and `/t/nosuch` on `app.P`, Then both responses are `404` with the same body.
- **AC-4.4** — Given S1 whose membership in tenant A is `invited` or `deactivated` (each in turn), When S1 requests `/t/acme` on `app.P`, Then the response is identical to `/t/nosuch`.
- **AC-4.5** — Given S1 with an active membership in tenant A, and tenant A in status `pending_verification`, `pending_approval`, `pending_payment`, `provisioning` or `purged` (each in turn), When S1 requests `/t/acme` on `app.P`, Then the response is identical to `/t/nosuch`.
- **AC-4.6** — Given S1 with an active membership in tenant A, and tenant A in status `trial`, `past_due`, `suspended` or `cancelled` (each in turn), When S1 requests `/t/acme` on `app.P`, Then the back office is entered (`200`, tenant A's context). What S1 may do there in each status is COR-08.
- **AC-4.7** — Given a guest (not signed in), When the guest requests `/t/acme` and `/t/nosuch` on `app.P`, Then both responses have the same status, the same body and, if they redirect, the same target apart from the requested path. (The sign-in page they lead to is ADM-01.)
- **AC-4.8** — Given an operator identity, When it requests `/t/acme` on `app.P`, Then the response is identical to `/t/nosuch` (operators have no memberships, D17).
- **AC-4.9** — Given S1 with an active membership in tenant A, When S1 requests `/t/acme` on `acme.S` or on `admin.P`, Then the back office is not entered and the response is `404`.

### US-5 Platform hosts never resolve a tenant
- **AC-5.1** — Given the hosts `admin.P`, `app.P`, `api.P`, `www.P` and `P` itself, When a guest requests `/` on each, Then no tenant context is entered, and the response is the platform's own behaviour for that host (until COR-03, ADM-01 and COR-25 give them pages, today's Welcome page at `/` and the framework `404` elsewhere), never a tenant home page and never a neutral tenant page.
- **AC-5.2** — Given the storefront domain equals the platform domain (`S = P`) and a registry entry whose subdomain is `app` (created outside the availability check, for example directly in a test), When a guest requests `/` on `app.P`, Then the response is the platform host's behaviour of AC-5.1, not that tenant's home page.
- **AC-5.3** — Given `S` differs from `P`, When a guest requests `/` on `admin.S`, `app.S`, `api.S` or `www.S`, Then each response is the neutral not-found page (reserved names are never tenant hosts on the storefront domain either).

### US-6 Reserved names and the availability check
- **AC-6.1** — Given each of the names `admin`, `app`, `api` and `www`, When a developer runs `tenants:create --slug <name>`, Then the command exits with a non-zero status and a message saying the name is reserved, and no tenant registry row and no tenant database are created.
- **AC-6.2** — Given a word on the maintained reserved list that is not a platform host (for example `signup`, `mail` or `status`), When `tenants:create --slug <word>` runs, Then it is refused as in AC-6.1.
- **AC-6.3** — Given a name that differs from a reserved word only in letter case (for example `Admin`), When `tenants:create --slug Admin` runs, Then it is refused and no tenant is created.
- **AC-6.4** — Given a name that is not a valid subdomain (an underscore, a leading or trailing hyphen, more than 63 characters, or starting with `xn--` *(assumption, Q-9)*), When `tenants:create --slug <name>` runs, Then it is refused with a message that explains the format, and no tenant is created.
- **AC-6.5** — Given tenant A with subdomain `acme`, When `tenants:create --slug acme` runs, Then it is refused with a message saying the name is taken, and tenant A is unchanged.
- **AC-6.6** — Given the shared availability check, When it is asked about `acme` (taken), `admin` (reserved), `Bad_Name` (invalid format) and `newshop` (free), Then it answers "taken", "reserved", "invalid" and "available" respectively, each with a human-readable reason, and it changes no data.
- **AC-6.7** — Given a tenant registry row in a `pending_*` status that holds the subdomain `held`, When the availability check is asked about `held`, Then it answers "taken".
- **AC-6.8** — Given a word is added to the reserved list, When a tenant is then created with that word, Then it is refused, with no application code change.
- **AC-6.9** — Given tenant A whose subdomain is added to the reserved list after A was created, When a guest requests `/` on `acme.S`, Then tenant A still resolves as in AC-1.1 *(assumption, Q-8)*.
- **AC-6.10** — Given two creations of the same free name that run at the same time, When both finish, Then exactly one tenant holds the name and the other creation is refused as taken.

### US-7 Local development
- **AC-7.1** — Given the default local configuration and the local demo tenants (`tenants:demo`), When a request for `/` arrives on the demo tenant's local storefront host, Then the response is `200` with the demo tenant's home page.
- **AC-7.2** — Given the local setup, When `tenants:demo` (or `tenants:create`) finishes, Then its output lists each tenant's storefront address and back-office address for the current configuration.
- **AC-7.3** *(manual check)* — Given a fresh clone on a supported developer machine (Linux, macOS, Windows with WSL2) after the documented setup, When the developer opens the addresses printed by AC-7.2 in a current desktop browser, Then the storefront page opens with no hosts-file edit, no DNS record and no internet connection.
- **AC-7.4** — Given the default local configuration, When a feature test sends a request with the host of any tenant created in that test, Then it is resolved exactly as on a real host, without the test configuring DNS.

### US-8 Domains per environment
- **AC-8.1** — Given configured domains `P = platform.example` and `S = shops.example`, When a guest requests `/` on `acme.shops.example`, Then tenant A's home page is served; and When staff S1 requests `/t/acme` on `app.platform.example`, Then tenant A's back office is entered. No code change is needed to switch to other values.
- **AC-8.2** — Given the production environment with no platform domain or no storefront domain configured, or with either set to the local default, When the application starts, Then it refuses to start and names the missing or invalid setting.
- **AC-8.3** — Given a non-production environment with no domains configured, When the application starts, Then it uses the local defaults of US-7.

### US-9 Freshness
- **AC-9.1** — Given tenant A open and its home page served on `acme.S`, When tenant A's status is changed to `suspended` in the registry, Then every request to `acme.S` that starts more than 60 seconds later answers the neutral unavailable page.
- **AC-9.2** — Given S1 entering tenant A's back office, When S1's membership is deactivated or tenant A moves to a status that cannot be entered (AC-4.5), Then every request to `/t/acme` that starts more than 60 seconds later answers as in AC-4.3.
- **AC-9.3** — Given a guest who requested `newshop.S` while no such tenant existed (and got the neutral not-found page), When tenant `newshop` is created and becomes `active`, Then a request to `newshop.S` that starts more than 60 seconds later answers `200` with its home page, without restarting the application.

## 6. Business rules & data
| ID | Rule |
|---|---|
| BR-1 | **Tenant subdomain.** A tenant's subdomain is its unique short name (the registry slug). Its storefront and learner area are served on `<subdomain>.<storefront domain>`. Exactly one label may precede the storefront domain. Changing a tenant's subdomain is out of scope (COR-05). |
| BR-2 | **One host, one tenant.** A host belongs to at most one tenant, platform-wide. A tenant may later have more hosts than its subdomain (custom domains, COR-07; `www.` for the house tenant, COR-25); resolution treats every registered host of a tenant the same way. |
| BR-3 | **Resolution order.** (1) A platform host (`admin.`, `app.`, `api.`, `www.` and the apex of the platform domain) is never a tenant host. (2) Otherwise a registered tenant host resolves to its tenant. (3) Otherwise the host is unknown and gets the neutral not-found page. This also holds when the storefront domain equals the platform domain (local development). Host matching ignores letter case, a trailing dot and the port. |
| BR-4 | **Storefront outcome by status** (from `state-machines.md` §1.1, simplified to two neutral pages, Q-1): `trial`, `active`, `past_due` → served; `suspended`, `provisioning`, `cancelled`, and a tenant whose database is missing, unreachable or behind → neutral unavailable page (`503`); `pending_verification`, `pending_approval`, `pending_payment`, `purged`, and unknown hosts → neutral not-found page (`404`). |
| BR-5 | **Back office entry.** The back office of tenant T is entered only on the platform's back-office host, at `/t/<T's subdomain>`, by a staff identity with an `active` membership in T, while T is in `trial`, `active`, `past_due`, `suspended` or `cancelled` (the current F-001a behaviour). Every other case (guest, no membership, inactive membership, operator, end user, other status, unknown subdomain) answers exactly like an unknown subdomain: `404`, or for a guest the same response as for an unknown subdomain (AC-4.7). What is allowed inside, per status, is COR-08. |
| BR-6 | **Neutral pages.** There are two: *not found* (`404`) and *temporarily unavailable* (`503`). Each is identical for every tenant and every host in the same situation (status and body, ignoring per-request tokens). Neither shows a tenant name, subdomain, logo, host, database, cluster, stack trace or debug detail, in any environment. They are in the platform's default language through translation keys, carry the platform's neutral styling (not a tenant's branding), ask search engines not to index them, and offer no link to any tenant. |
| BR-7 | **Reserved names.** A name on the reserved list can never be a tenant subdomain, in any letter case. The list always contains the platform hosts `admin`, `app`, `api`, `www`, plus a maintained list of words. Proposed starting list *(assumption, Q-7)*: `ingest`, `signup`, `login`, `auth`, `sso`, `account`, `accounts`, `billing`, `pay`, `checkout`, `mail`, `email`, `smtp`, `imap`, `pop`, `mx`, `ftp`, `support`, `help`, `status`, `docs`, `blog`, `cdn`, `static`, `assets`, `media`, `files`, `console`, `dashboard`, `root`, `system`, `internal`, `staging`, `dev`, `test`, `corevia`. `demo` and `house` are not reserved (local demo tenants use them). |
| BR-8 | **Name format.** A subdomain is 1 to 63 characters of lowercase letters `a–z`, digits and hyphens, not starting or ending with a hyphen (today's `tenants:create` rule), and not starting with `xn--` *(assumption, Q-9)*. |
| BR-9 | **Availability check.** One shared check answers, for a proposed name: `invalid` (BR-8), `reserved` (BR-7), `taken` (held by any registry row in any status except deleted rows, including `pending_*` and `purged` tombstones *(assumption, Q-8)*), or `available`, with a reason. Every way of creating a tenant uses it (today `tenants:create`; COR-05 `ProvisionTenant`; SIGN-05). It never changes data. Concurrent creations of the same name end with exactly one tenant (AC-6.10). |
| BR-10 | **Reserved list changes are forward-only.** Adding a word blocks new tenants from then on; an existing tenant that already holds the word keeps its subdomain and keeps resolving (Q-8). Removing a word is allowed. |
| BR-11 | **Freshness.** A change of tenant status, of a membership, or a newly opened tenant takes effect for new requests within 60 seconds *(assumption, Q-10)*. |
| BR-12 | **No cross-host leakage.** Sessions are bound to the host they were created on (ADR-0004 §3): a session on a tenant host is never valid on another tenant's host or on a platform host, and the reverse. Links and redirects produced in a tenant's context use that tenant's resolved host, never a host value taken unchecked from the request. |
| BR-13 | **Fail closed.** If resolution cannot complete (for example the central registry is unreachable), the request gets the neutral unavailable page and runs in no tenant's context. It never falls back to another tenant or to a default (F-001 BR-13). |

Data to store (conceptual, not a schema):
- **Tenant host**: a host name, the tenant it belongs to, and whether it is the tenant's subdomain (from COR-02) or a later kind (custom domain, COR-07). Unique platform-wide. In COR-02 every tenant's only host is its subdomain on the storefront domain.
- **Reserved name**: the word, why it is reserved (platform host, future feature, brand, abuse), and when it was added. Central, platform-level data.
- **Configuration per environment**: the platform domain and the storefront domain.
- Existing data reused, unchanged: the tenant registry entry (slug, name, status, house flag), its database entry, and staff memberships (F-001a).

## 7. Non-functional requirements
- **Performance:** resolving the tenant adds at most 5 ms at p95 to a request for a host seen in the last minute, and at most 50 ms at p95 for a first request *(assumption, Q-10)*. An unknown host costs no more than a known one, so bursts of random subdomains cannot load the tenant databases (no tenant database is touched for an unknown or non-open host).
- **Security / authorization:**
  - The `404` for a tenant without membership is indistinguishable from the `404` for a tenant that does not exist (ADR-0004 "404, not 403").
  - The only thing a visitor can learn from the storefront domain is whether a subdomain is currently unavailable (`503`) or not found (`404`) (Q-1). Nothing else differs between tenants.
  - Requests with unexpected or forged host values never resolve a tenant other than the one the host is registered to, and never show a framework debug page.
  - The availability check (US-6) reveals whether a name is taken; it is used only by operators and developers in COR-02, and SIGN-05 adds its own rate limits (SIGN-11).
- **Availability:** one tenant's database outage or suspension never changes the response on another tenant's host (AC-1.7, AC-3.3). Resolution needs only the central registry; if the registry is unreachable, requests fail closed with the neutral unavailable page (BR-13).
- **Local development and testability:** default local settings work with no per-tenant network configuration on Linux, macOS and Windows with WSL2 (US-7). Feature tests can address any test tenant by its host (AC-7.4). The architect chooses the local domain.
- **i18n:** neutral page text goes through translation keys in English identifiers (AGENTS.md); shown in the platform default language (Q-11).
- **Accessibility:** the neutral pages and minimal pages are readable at 320 px width, have a page title and a single main heading, and meet WCAG 2.1 AA colour contrast.

## 8. UI flow (sketch)
- **Pages / screens:**
  - *Tenant home (minimal placeholder)*, on `<subdomain>.<storefront domain>/`: shows the tenant's display name only. Replaced by the storefront (SF) and CMS home page later (Q-4).
  - *Back-office landing (minimal placeholder)*, on `app.<platform domain>/t/<subdomain>`: shows the tenant's display name only. Replaced by ADM-01's back office (Q-4).
  - *Neutral not-found page* (`404`) and *neutral unavailable page* (`503`): a short message ("This page could not be found." / "This site is temporarily unavailable. Please try again later." — final copy by the product owner), no tenant details, no links to tenants.
- **Error and empty states:**
  - Unknown, purged or not-yet-open tenant on a storefront host: neutral not-found.
  - Suspended, provisioning, cancelled tenant, or a tenant whose data cannot be served: neutral unavailable.
  - Back office without the right to enter: `404`, the same as an unknown tenant; guest: the same response for existing and unknown tenants (sign-in comes with ADM-01).
  - Platform hosts: today's Welcome page at `/` until COR-03, ADM-01 and COR-25 add theirs.

## 9. Open questions
| # | Question | Who answers | Answer |
|---|---|---|---|
| Q-1 | **Blocks design.** Should the storefront distinguish "not found" (`404`: unknown, purged, `pending_*`) from "temporarily unavailable" (`503`: suspended, provisioning, cancelled, database not serving), as BR-4 proposes, or answer one identical page for all? This also answers F-001 Q-13. **Recommended:** two pages as proposed. A `404` for a paying tenant during a short suspension or outage tells search engines the shop is gone; the only thing revealed is that a subdomain is in use, which is not tenant data. Cancelled tenants get `503` during retention because they may reactivate (Q36). | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-2 | **Blocks design.** Is the storefront domain a **separate registrable domain** from the platform domain (ADR-0007 domain map: platform hosts on `corevia.com`, storefronts on for example `corevia.site`), rather than a subdomain of the platform domain as the COR-02 catalogue row says? **Recommended:** yes, separate, as ADR-0007 argues (cookie isolation, phishing, its own wildcard certificate), with both configurable and allowed to be equal in local development (BR-3). The catalogue row's wording should then be aligned by the product manager. | Product owner, with the tech lead || Accepted as recommended (product owner, 2026-12-03). |
| Q-3 | Which concrete domains are used (Q28: availability and trademark check, registration)? **Recommended:** not blocking. COR-02 treats both domains as configuration (US-8); staging uses a placeholder domain until registration; production needs the answer before go-live. | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-4 | **Blocks design.** Does COR-02 ship the two minimal placeholder pages (tenant home showing the display name, back-office landing showing the display name), so that resolution is observable before SF, CMS and ADM-01? **Recommended:** yes; they are replaced, not extended, by those items. | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-5 | How is the back-office path checked before ADM-01 provides staff sign-in? **Recommended:** by feature tests that sign a staff identity in directly; no sign-in page, local-only login or dev shortcut is built in COR-02. A manual end-to-end check of `app.<domain>/t/<subdomain>` waits for ADM-01 (row 10 of the backlog). | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-6 | Should a staff member see their tenant's storefront when it is suspended or not yet open (a preview), rather than the neutral page? **Recommended:** no in COR-02; everyone gets the neutral page. A staff preview can be a later Should item (ADM or SF). | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-7 | What is the starting reserved list, and who maintains it at the MVP? **Recommended:** the BR-7 list; maintained by the team through a release (reviewed data change, no code change), with console editing considered in COR-03 or later. | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-8 | (a) Does a tenant whose subdomain becomes reserved later keep it (BR-10)? (b) Does a `purged` tenant's tombstone keep holding its subdomain? **Recommended:** (a) yes, keep it and let the operator rename it by hand if needed; (b) yes, hold it for the retention period (Q36), so a deleted shop's address is not taken over by someone else while links and search results still point to it; release it afterwards (state-machines says "the host is released" at purge, so the architect and product owner must pick one). | Product owner || Accepted as recommended (2026-12-03): (a) keep; (b) a purged tenant holds its subdomain for the retention period, then releases it. `state-machines.md` §1.1 must be aligned. |
| Q-9 | Name format: reserve the `xn--` prefix (internationalised, look-alike names), and set a minimum length? **Recommended:** refuse `xn--` now; keep the minimum at 1 character for operator-created tenants, and decide a minimum (for example 3) for self-service in SIGN-05. | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-10 | Are 60 seconds for freshness (BR-11) and 5 ms / 50 ms p95 for resolution (§7) acceptable? **Recommended:** yes for the MVP; an operator suspension for legal reasons may later need "immediate", which ADR-0008 §2.2 already covers by invalidating the cached registry entry. | Product owner, with the tech lead || Accepted as recommended (product owner, 2026-12-03). |
| Q-11 | In which language are the neutral pages shown, since no tenant (and so no tenant language) is known? **Recommended:** the platform default language, with English and Vietnamese translations, chosen by the browser's preferred language when it is one of the two. | Product owner || Accepted as recommended (product owner, 2026-12-03). |
| Q-12 | Is mapping `www.<platform domain>` to the house tenant (and the apex redirect) part of COR-25 rather than COR-02? **Recommended:** yes, COR-25; COR-02 only guarantees that `www.` and the apex never resolve as a tenant subdomain (US-5) and that a tenant can have extra hosts later (BR-2). | Product owner || Accepted as recommended (product owner, 2026-12-03). |

Q-1, Q-2 and Q-4 block design. The others have a recommended answer that can be accepted at G1.

## 10. Approval
- [x] Approved by the product owner on 2026-12-03 (G1), accepting the recommended answer to every open question (Q-1 to Q-12): two neutral pages (404 and 503), a storefront domain separate from the platform domain, and the two placeholder pages.
