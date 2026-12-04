---
feature: F-002-tenant-resolution
title: Tenant resolution through the central registry, with reserved host names
stage: architecture
status: approved          # draft | approved
owner: tech-architect
requirements: ./requirements.md
updated: 2026-12-03
---

# F-002 Tenant resolution — Technical design

Framework: `go.laravel.com` v0.1.1. Guides are cited as `file.md#anchor`, and signatures marked "go doc" were read with `go doc` from the installed module. The decisions that reach beyond this feature are in **[ADR-0011](../../architecture/adr/0011-host-resolution-and-surface-routing.md)** (accepted at G2 together with this document).

## 1. Solution summary

COR-02 installs the host gate that F-001a prepared but left unused:
- **Configuration.** Two configured domains: the platform domain `P` and the storefront domain `S`. Both default to `localhost` outside production, and production refuses wrong values.
- **Host gate.** `tenancy.ResolveHost`, prepended to the global middleware, is given a real lookup, `tenancy.Hosts`. It classifies each host as a platform host, a tenant subdomain (looked up by the registry slug, with a 30 s in-process cache), or unknown.
- **Neutral pages.** Unknown and closed hosts get one of two neutral pages, `404` or `503`. Open tenants run inside F-001's `tenancy.Run` and request transaction.
- **Routes.** Routes are organised in surface groups that are registered from `Options.Register`, because they depend on the configured domains: platform hosts, the back office at `app.P/t/{tenant}` (F-001's `tenancy.Scope`), and the storefront `{tenant}.S`. Two minimal Inertia pages make resolution observable.
- **Reserved names.** A central `core_reserved_slugs` table and one shared availability check, `tenancy.CheckName`, are used by `tenants:create` and `tenants:demo` now, and by COR-05 and SIGN-05 later.

Main trade-offs:
- No `core_tenant_domains` rows for subdomains: the slug is the subdomain (BR-1), so registry data does not depend on the environment's domain. COR-07 adds the table for custom hosts.
- Some router behaviour is known only from the framework source (V-1), so the tests pin it.
- Freshness is per process (TTL), not invalidated across processes (BR-11 allows 60 s).

## 2. Data model

### Models (`models/`)
| Model | Key fields | Relationships |
|---|---|---|
| `ReservedSlug` (`models/tenant.go`, beside `Tenant`) | `ID int64`, `Slug string`, `Reason ReservedReason` (`platform_host`, `future_feature`, `brand`, `abuse`), `CreatedAt` (when it was added), `UpdatedAt`. `TableName() = "core_reserved_slugs"` | None. Read only by `tenancy.CheckName`. |
| `Tenant` (existing) | unchanged. `Slug` is the tenant's subdomain (BR-1). | — |

No other model changes. Memberships, the database row and clusters are reused as F-001a built them.

### Migrations (`database/migrations/`, central, forward-only, registered in `migrations.All`)
| File | Change | Indexes / constraints |
|---|---|---|
| `2026_12_05_100000_create_core_reserved_slugs_table.go` | `id`, `slug` string(63), `reason` string(16), timestamps | `core_reserved_slugs_slug_unique`. Check `core_reserved_slugs_slug_lower_check`: `slug = lower(slug)`. Check `core_reserved_slugs_reason_check`: `reason in ('platform_host', 'future_feature', 'brand', 'abuse')`. |
| `2026_12_05_100100_seed_core_reserved_slugs.go` | Inserts the BR-7 starting list with `db.Exec` (`migrations.md`): `insert … on conflict (slug) do nothing`. `admin`, `app`, `api`, `www` → `platform_host`; `corevia` → `brand`; `root`, `system`, `internal`, `staging`, `dev`, `test` → `abuse`; every other word → `future_feature`. `demo` and `house` are not in the list. | — |

- Both migrations are additive. The new table is empty before the seed, and the seed is idempotent, so they are safe on a populated central database.
- No tenant migration. `core_tenants` is unchanged.
- **Maintaining the list (BR-7, BR-10, Q-7):** a word is added with a new forward-only migration that inserts one row. It is a reviewed data change through a release, and no application code changes (AC-6.8). A word is removed with a migration that deletes the row. Adding a word never touches tenants that already hold it (AC-6.9).
- `database/migrations/central.go`: add `"core_reserved_slugs": "Reserved tenant subdomains, checked before a tenant exists (COR-02, ADR-0007 §5.6)."` to `CentralTables`. The schema guard requires this.
- **No `core_tenant_domains` table** (ADR-0011 §2). `domain-model.md` is aligned in this stage.

### Factories / seeders
- `database/factories/tenant.go`: `ReservedSlug` (reason `future_feature`).
- `tenancy/tenancytest`: two new options, `Slug(string)` and `Named(string)`. They let tests create "Tenant A" as `acme` / "Acme Shop" (requirements §5 conventions). They also need a helper, `StorefrontURL(client, tenant, path)`, which returns `http://<slug>.<S><path>`.
- No seeder change. Demo tenants still come from `tenants:demo` (F-001 D-15).

## 3. HTTP surface

### 3.1 Configuration (`services/services.go`)

A small settings struct, as `configuration.md#your-own-settings` describes:

```go
type Platform struct {
	Domain           string        // PLATFORM_DOMAIN, default "localhost" outside production
	StorefrontDomain string        // STOREFRONT_DOMAIN, default "localhost" outside production
	Locale           string        // PLATFORM_LOCALE, "en" (default) or "vi": the language of the neutral pages (Q-11)
	HostTTL          time.Duration // TENANT_HOST_TTL, default 30s (BR-11)
	MaxHosts         int           // TENANT_HOSTS_MAX, default 10000: entries in the host cache
}

func LoadPlatform(env *config.Env) (Platform, error)
```

- `Services` gains `Platform Platform`, set by `services.New` with `LoadPlatform(env)`. Its error is also recorded on `env` through `env.Value`, so startup refuses (`go doc config.Env.Value`, `config.Env.Err`).
- **Values** are parsed with `env.Value(name, fallback, parse)`. `parse` trims the value, lowercases it, drops one trailing dot, and refuses anything that is not dot-separated host labels: no scheme, port or path.
- **Production** (`APP_ENV=production`):
  - missing → `env.Require` records "PLATFORM_DOMAIN is not set" (or STOREFRONT_DOMAIN);
  - `localhost` or `*.localhost` → "…is set to "localhost", which is the local default and can't serve production";
  - an IP address → refused;
  - `S == P`, or one under the other → "STOREFRONT_DOMAIN … must be a separate registrable domain from PLATFORM_DOMAIN (ADR-0007)".

  This covers AC-8.2. Outside production, missing values fall back to `localhost` (AC-8.3), and `S == P` is allowed (BR-3).
- **`SESSION_DOMAIN`** must be empty in every environment. A non-empty value records "SESSION_DOMAIN must be empty: sessions are host-only (ADR-0004 §3, BR-12)".
- `bootstrap`'s `Register` also calls `LoadPlatform(app.Env())` and returns its error. That stops `laravel.New` (go doc `laravel.New`: "an error joining every startup problem").
- The production refusal applies to every command too, `migrate` included. This is intended: production cannot run without its domains. A fresh clone works without a `.env`, because the defaults apply outside production (`configuration.md` note on secrets).
- `.env.example` documents both domains, with the local defaults and a comment.
- `tests/tests.go` adds `"PLATFORM_DOMAIN": "example.com"` to `Environment`. `example.com` is the host the test client uses for relative URLs (`webtest` builds requests with `httptest.NewRequest`), so existing relative-URL tests stay platform requests. `STOREFRONT_DOMAIN` keeps the local default `localhost`, and test tenant hosts are `<slug>.localhost` (AC-7.4).

### 3.2 Host classification and lookup (`tenancy/hosts.go`)

```go
type Hosts struct { /* platform Platform; mu sync.Mutex; entries map[string]hostEntry */ }

func NewHosts(platform services.Platform) *Hosts
func (h *Hosts) Lookup(ctx context.Context, host string) (ID, error)   // the ResolveHost.Lookup
func Normalize(host string) string                                       // lowercase, no port, no trailing dot (BR-3)

var PlatformLabels = []string{"admin", "app", "api", "www"}             // BR-3 (1), US-5; code, not data
var ErrClosedTenant error                                                // 503 class: a known tenant that cannot be served now
```

`Lookup` follows BR-3, and ADR-0011 §2 gives the order:

| Host (after `Normalize`) | Result |
|---|---|
| `P`, or `<l>.P` with `l` in `PlatformLabels` | `ErrNotTenantHost`. The request passes untouched (AC-5.1, AC-5.2: this is checked first, so it also wins when `S = P`). |
| `<label>.S`, where `label` is one DNS label and not in `PlatformLabels` | registry lookup by slug (next table) |
| `<platform label>.S` when `S ≠ P` | `ErrUnknownTenant` (AC-5.3) |
| anything else: an IP address, a foreign domain, `S` itself, nested labels `shop.acme.S`, other `<x>.P` when `S ≠ P` | `ErrUnknownTenant` (AC-1.5, AC-2.3) |

Registry lookup, one central query on the unique slug index: `select id, status from core_tenants where slug = ?` (the request context is central at this point). The result by status (BR-4):

| Status | Result |
|---|---|
| `trial`, `active`, `past_due` | the tenant's `ID` → served |
| `provisioning`, `suspended`, `cancelled` | `ErrClosedTenant` → neutral unavailable (`503`) |
| `pending_verification`, `pending_approval`, `pending_payment`, `purged`, no row | `ErrUnknownTenant` → neutral not-found (`404`) |

- **One host, one tenant (BR-2):** a subdomain host maps to exactly one row through `core_tenants_slug_unique`. COR-07 adds custom hosts as a later step in the same lookup, unique platform-wide in its own table, and returns the same statuses-to-outcome mapping.
- **Reserved words** are not consulted here. A tenant whose slug became reserved later keeps resolving (BR-10, AC-6.9). Only the four platform labels are blocked by code.
- **Cache.** `Normalize`d host → `{id, outcome, resolvedAt}`, including negative outcomes, behind a `sync.Mutex` (`services.md#shared-state-and-concurrency`).
  - An entry is trusted while `date.Now(ctx) - resolvedAt < HostTTL` (30 s), so tests can move the clock (`testing.md#time-travel`).
  - When the map reaches `MaxHosts`, expired entries are dropped, then the whole map is cleared if it is still full. Memory stays bounded under bursts of random subdomains.
  - A miss costs one indexed central query whether the host is known or not. No tenant database is touched for an unknown or closed host (§7 NFR).
- `Hosts` is built per application instance in `Register` (§3.4). The cache never outlives a test application.

### 3.3 Changes to `tenancy/http.go`

`ResolveHost.Handle` becomes:

```
host := Normalize(r.Host); keep the port; r.Host = normalised host[:port]     (BR-3: the router then sees what the lookup saw, V-1)
id, err := Lookup(r, r.Host)
 ├─ ErrNotTenantHost  → next(r)
 ├─ ErrUnknownTenant  → NotFoundPage(r)                                  (BR-4, BR-6)
 ├─ ErrClosedTenant   → UnavailablePage(r)                               (BR-4)
 ├─ other error       → r.Report(err); UnavailablePage(r)                (BR-13: registry unreachable, fail closed, no tenant entered)
 └─ id                → serve(r, id, next, …, UnavailablePage)           (F-001: Run + request transaction)
```

- `serve` takes the "unavailable" response builder as a parameter. `ResolveHost` passes `UnavailablePage`, so a missing, unreachable or behind tenant database also answers the neutral `503` (AC-1.7, AC-3.3). `Scope` (back office) keeps F-001's framework `503` (`unavailableResponse`). The back office is not a neutral-page surface (BR-6 covers hosts).
- `r.Report(err)` (go doc `web.Request.Report`) logs the registry failure without showing it. Structured tenant logging stays F-001b (AC-22.2).
- New route-group middleware, `tenancy.Storefront`:

  ```go
  // Storefront answers 404 unless the request is bound to the tenant whose slug is the {tenant} host label.
  type Storefront struct{}
  ```

  It checks `FromContext(r)` and `Current(r).Slug == r.PathValue("tenant")`. This matters only when `S = P`: the router can then offer storefront routes to a platform host (ADR-0011 §3, V-1). It also checks that the router and the resolver agree.

### 3.4 Wiring (`bootstrap/app.go`)

`Options.Register` (go doc `laravel.Options`; `packages.md` documents `Registrar.Env`, `Web`, `Middleware`):

```go
Register: func(app *laravel.Registrar) error {
	platform, err := services.LoadPlatform(app.Env())
	if err != nil {
		return err                                                        // AC-8.2
	}
	hosts := tenancy.NewHosts(platform)
	app.Middleware(func(m *laravel.Middleware) {
		m.Global.Prepend(tenancy.ResolveHost{Lookup: hosts.Lookup})      // before TrustHosts and the session (B1)
		m.Replace(middleware.TrustHosts{Hosts: []string{platform.Domain, "*." + platform.Domain, "*." + platform.StorefrontDomain}})
	})
	app.Web(routes.Surfaces(platform))

	return nil
},
```

- `TrustHosts` checks hosts only in production (`middleware.md#trusting-hosts`). It sees only hosts that the gate let through, so it is defence in depth (ADR-0004 §3 had proposed `"*"`).
- The `/up` health route runs before any middleware, on any host (`routing.md#the-health-route`). Load balancer probes by IP address still work.
- `Errors.Render` is not used (F-001 DV-10). The neutral pages are built by `tenancy` itself.

### 3.5 Routes

`routes/surfaces.go` (new) has `func Surfaces(platform services.Platform) func(*routing.Router, *config.Config)`. `routes/web.go` keeps only the fallback. Its `route.Get("/", welcome.Show)` moves into the platform groups, because a route without a domain answers on every host, tenant hosts included (ADR-0011 §3).

| Method | Host | URI | Handler (package.Func) | Middleware / policy | Inertia page / response |
|---|---|---|---|---|---|
| GET | `P`, `admin.P`, `app.P`, `api.P`, `www.P` (one `route.Domain` group each) | `/` | `welcome.Show` (existing) | web group | `Welcome` (AC-5.1) |
| GET | `app.P` | `/t/{tenant}` | `backofficehome.Show` (new), name `backoffice.home` | web group, `tenancy.Scope` (F-001: active staff membership, enterable status, 404 otherwise) | `BackOffice/Home` (AC-4.x) |
| GET | `{tenant}.S` | `/` | `storefronthome.Show` (new), name `storefront.home` | web group, `tenancy.Storefront` | `Storefront/Home` (AC-1.x) |
| any | any | unmatched path | existing fallback in `routes/web.go` | web group | `404` through the Inertia `Error` page (the "framework 404" of AC-5.1) |
| any | unknown or closed host | any | none: answered by `ResolveHost` | global | neutral page (§5) |

- **No `auth.Authenticate` on the back-office route** in COR-02. There is no sign-in route until ADM-01. `Scope` already answers `404` to a guest, with the same body as for an unknown slug (AC-4.7, BR-5). ADM-01 adds `auth.Authenticate` with its sign-in redirect, whose target differs only by the requested path, which AC-4.7 allows.
- `/t/{tenant}` exists only in the `app.P` group. On `acme.S` or `admin.P` it matches nothing and answers the fallback `404` (AC-4.9).
- Later features add routes to these groups: storefront and learner area to `{tenant}.S`, back office to `app.P` under `/t/{tenant}`, console to `admin.P` (COR-03). Never to the bare router.
- `routes/api.go` (`/api/version`) is unchanged. It answers on every host until INT-06 moves the API to `api.P` (ADR-0011 "Revisit"). It touches no tenant data.

Handlers (resource-oriented, `Show` only; F-001 conventions):
- `handlers/storefronthome/storefronthome.go`: `Show` reads `tenancy.Current(r)` and returns `inertia.Render("Storefront/Home", inertia.Props{"tenant": map[string]string{"name": tenant.Name}})`.
- `handlers/backofficehome/backofficehome.go`: `Show`, the same with `"BackOffice/Home"`.

Each page receives only the display name, plus the existing shared props `name` (APP_NAME) and `status`. Neither page shows the slug or any other tenant's data (AC-1.2, AC-4.2).

**Input structs and validation:** none. No route accepts input. Subdomain names are validated by `tenancy.CheckName` (§3.6), not by request rules.

### 3.6 Reserved names and the availability check (`tenancy/names.go`)

```go
type Availability string
const (
	Available Availability = "available"
	Invalid   Availability = "invalid"
	Reserved  Availability = "reserved"
	Taken     Availability = "taken"
)

type NameCheck struct {
	Name         string        // the normalised name that was checked (lowercased, trimmed)
	Availability Availability
	Reason       string        // human-readable, English (AC-6.6)
}
func (c NameCheck) Err() error                                          // nil when available; otherwise an error whose text is Reason

func CheckName(ctx context.Context, name string) (NameCheck, error)      // read-only (BR-9, AC-6.6)
func CreateTenant(ctx context.Context, tenant models.Tenant) (models.Tenant, error) // CheckName + insert (BR-9, AC-6.10)
```

**`CheckName`**, in this order:
1. **Normalise:** trim, then `strings.ToLower`. A name is refused in any letter case (BR-7, AC-6.3): `Admin` is checked as `admin` and answers `reserved`.
2. **Format (BR-8):** `^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$` and no `xn--` prefix. Otherwise `invalid`, with the reason "use 1 to 63 lowercase letters, digits and hyphens, not starting or ending with a hyphen, and not starting with xn--" (AC-6.4). The regular expression moves here from `commands/tenants_create.go`.
3. **Reserved (BR-7):** the name is in `PlatformLabels`, or there is a row in `core_reserved_slugs`. Answer `reserved`, "… is reserved for the platform" (AC-6.1, AC-6.2).
4. **Taken (BR-9):** any `core_tenants` row has this slug, in any status. This includes `pending_*` rows (AC-6.7) and `purged` tombstones while they hold the name (§6). Answer `taken`, "… is already taken" (AC-6.5).
5. Otherwise `available`.

Steps 3 and 4 use one central query. `CheckName` writes nothing.

**`CreateTenant`:**
- It runs `CheckName`. When the result is not `available`, it returns `check.Err()` and inserts nothing.
- Otherwise it calls `model.Create` with `Slug = check.Name`.
- If two creations race past the check, the existing `core_tenants_slug_unique` constraint settles it. `db.IsUniqueViolation(err)` (`database.md#handling-errors`) becomes the same `taken` error (AC-6.10).
- It creates only the registry row. The callers create the database (`tenants:create` and `tenants:demo` now; `ProvisionTenant` in COR-05, which will call `CheckName` or `CreateTenant` inside its own transaction).
- SIGN-05 calls `CheckName` from a handler, with its own rate limits (SIGN-11, §7 NFR).

### 3.7 Commands

**`commands/tenants_create.go`:**
- It drops its own `slugPattern` and calls `tenancy.CreateTenant`. An existing slug is now **refused as taken**, with a non-zero exit (AC-6.5). Today a rerun reports "ready" (see §7 D-9).
- `--slug Admin` → reserved (AC-6.3). `--slug NewShop` creates `newshop`.
- After success it prints the tenant's addresses (AC-7.2).

**`commands/tenants_demo.go`:**
- `ensureTenant` keeps its idempotent lookup by slug. Only when the slug is absent does it call `tenancy.CreateTenant` (BR-9 "every way of creating a tenant").
- After each run it prints, for every demo tenant, a line like `demo  storefront http://demo.localhost:8000/  back office http://app.localhost:8000/t/demo`.

**Addresses:** `services.Platform` gets two helpers, `StorefrontURL(appURL, slug string)` and `BackOfficeURL(appURL, slug string)`. They take the scheme and port from `APP_URL` (`config.From(ctx).App.URL`) and the hosts from the configured domains.

### 3.8 F-001 test fixture migration (`tenancy/tenancytest/fixture`)

The production `ResolveHost` now runs in every application. The fixture therefore:
- stops prepending its own `ResolveHost` and deletes `lookupTenantHost` and `TenantHostSuffix`;
- keeps its routes without a domain (`/_fixture/login`, `/_fixture/me`). Those still answer on tenant hosts, bound by the real gate.

F-001 tests change in two ways:
- they address tenant hosts as `<slug>.<S>`, using `tenancytest.StorefrontURL`;
- a test that relied on a `suspended` or `cancelled` tenant being served on its host now expects the neutral `503` (BR-4). Back-office (`Scope`) behaviour is unchanged.

## 4. Background work

| Kind | Name | Trigger | Idempotent? | Retry |
|---|---|---|---|---|
| — | none | — | — | — |

- COR-02 adds no job, workflow, listener or schedule.
- Freshness comes from TTLs, not from invalidation events: the host cache (30 s) and F-001's registry TTL (30 s, used only once a host is open).
- The slug release at the end of the purge hold (§6) is COR-16's daily sweep.

## 5. Frontend and neutral pages

| Page | Props | Forms / actions |
|---|---|---|
| `resources/js/pages/Storefront/Home.tsx` (Inertia) | `tenant: { name: string }` + shared `name`, `status` | none. `<Head title={tenant.name} />`, a single `<h1>` with the display name, readable at 320 px, AA contrast (§7 NFR). Placeholder only, replaced by SF/CMS (Q-4). |
| `resources/js/pages/BackOffice/Home.tsx` (Inertia) | same | none. Same accessibility rules. Replaced by ADM-01 (Q-4). |
| `resources/views/neutral.html` (server view, not Inertia) | `Locale`, `Title`, `Message` | none. No link, no script, no tenant asset. |

**Neutral pages** (`tenancy/neutral.go`, BR-6):

```go
func NotFoundPage(r *web.Request) *web.Response    // 404
func UnavailablePage(r *web.Request) *web.Response // 503
```

- **Body:**
  - For a JSON client (`r.ExpectsJSON()`, go doc): `web.JSON(map[string]string{"message": <translated message>}).WithStatus(status)` (AC-2.6).
  - Otherwise `view.Render(r, "neutral", page)` (go doc `view.Render`), wrapped in `web.HTML(...)`, `.WithStatus(status)`. These run before the web group, so there is no Inertia, session or CSRF token, and every body is byte-identical for the same situation (AC-2.2, AC-3.3).
- **Headers:** `X-Robots-Tag: noindex` and `Cache-Control: no-store` on both (AC-2.7). The `no-store` header stops a cached `404` from hiding a tenant that has just opened (AC-9.3).
- **View:** `<html lang="{{.Locale}}">`, `<meta name="viewport" …>`, `<meta name="robots" content="noindex">`, `<title>{{.Title}}</title>`, one `<main>` with one `<h1>{{.Title}}</h1>` and a `<p>{{.Message}}</p>`. Inline neutral CSS: system font, dark text on white, AA contrast. No Vite tags, no tenant branding, no link.
- **The page never varies** by tenant, host, environment or `APP_DEBUG`. It is built by Core and never rendered from an error, so no debug page can appear (BR-6, §7 security).
- **Language (Q-11):** `en` or `vi`, chosen from `Accept-Language` when one of them is preferred, otherwise `services.Platform.Locale`.
- **Copy:** from `resources/lang/en.json` and `resources/lang/vi.json`, embedded by the `resources` package (`resources.Lang`). The keys are English identifiers:
  - `neutral.not_found.title` "Page not found", `neutral.not_found.message` "This page could not be found.";
  - `neutral.unavailable.title` "Temporarily unavailable", `neutral.unavailable.message` "This site is temporarily unavailable. Please try again later.";
  - Vietnamese values in `vi.json`.

  The product owner confirms the final copy (requirements §8). These files are the interim translation mechanism until the localisation ADR and PLT-05 (ADR-0011 §4).

## 6. Authorization and security

- **Policies:** no new `auth.Ability`.
  - The back office relies on F-001's `tenancy.Scope`: staff kind, `active` membership, enterable status; every other case answers `404` (BR-5, AC-4.3 to AC-4.8).
  - The storefront has no authorization in COR-02: guests only, and CUS-01 adds end-user sign-in.
- **404, not 403:** unknown, pending and purged tenants, foreign hosts, and back-office requests without a membership all answer `404` with one body per surface (ADR-0004).
- **The only signal a visitor can extract** is `404` versus `503` on a storefront host (Q-1, §7 NFR).
- **Forged or odd hosts:**
  - the lookup sees only the normalised `Host`;
  - foreign hosts, IP addresses and nested labels never resolve;
  - `X-Forwarded-*` headers are ignored unless they come from a trusted proxy (`middleware.md#trusting-proxies`);
  - `TrustHosts` lists only `P`, `*.P` and `*.S` in production.
- **Fail closed (BR-13):**
  - the registry is unreachable → neutral `503`, no tenant entered;
  - the tenant database cannot serve → neutral `503` (F-001 `isUnavailable`);
  - one tenant's failure never changes another host's response (AC-1.7);
  - there is no fallback to a default tenant.
- **Cross-host leakage (BR-12):**
  - cookies are host-only: `SESSION_DOMAIN` must be empty, and startup enforces it (§3.1);
  - F-001's `Realm` logs out a session presented on another realm;
  - storefront links are built with `urls.Route(r, "storefront.home", "tenant", current.Slug)`, so the host comes from configuration plus the resolved slug, never from request headers (AC-1.8, V-3);
  - redirects inside a tenant use relative paths or such named routes.
- **Writes on closed tenants:** a `POST` to a suspended tenant's host is answered by the gate before any tenant database or CSRF check runs (AC-3.4).
- **Enumeration:** `CheckName` reveals whether a name is taken. In COR-02 only commands (developers and operators) call it. SIGN-05 adds rate limits (SIGN-11).
- **Risks and mitigations:**

| Risk | Mitigation |
|---|---|
| A route registered without a domain is reachable on every tenant host | Convention (ADR-0011 §3), code review, and the ADR's follow-up route guard. The fallback and the `/api` routes are the only routes without a domain in COR-02. |
| `S = P` lets storefront routes match platform hosts (development only; production refuses `S = P`) | `tenancy.Storefront` guard, tested by AC-5.2 |
| A stale host cache serves a just-suspended tenant | TTL 30 s plus the registry TTL ≤ 60 s (BR-11), tested by AC-9.1. An "immediate" suspension needs shared invalidation later (Q-10). |
| A burst of random subdomains | One indexed central query each, a bounded cache, and no tenant database touched. Rate limiting is SIGN-11 and the edge (out of scope). |
| A neutral page leaks a detail through debug output | The pages are built directly, never from `web.Fail`. The tests compare bodies across tenants and grep for names, subdomains, hosts and database names. |

## 7. Design decisions

| # | Decision | Rejected alternatives | Rationale |
|---|---|---|---|
| D-1 | **Subdomain = registry slug, resolved by slug**; no `core_tenant_domains` rows for subdomains (ADR-0011 §2) | A `core_tenant_domains` row with the full host per tenant (ADR-0008 §2.3, `domain-model.md`) | BR-1 makes the slug the subdomain. Full hosts in data would change with `STOREFRONT_DOMAIN` (staging placeholder, Q-3) and duplicate the slug. COR-07 adds the table for custom hosts. |
| D-2 | **Surface route groups registered from `Options.Register`** (`routes.Surfaces(platform)`) | Host-agnostic routes with handlers that switch; reading env in `bootstrap.Options()` | `routes.Web` cannot see application settings. `Register` sees the test environment (go doc `Options.Register`), so each test can choose its domains (AC-5.2, AC-8.1). |
| D-3 | **Storefront routes in a `{tenant}.S` domain group** plus the `tenancy.Storefront` guard | Storefront routes without a domain | Named storefront routes build correct absolute URLs from the slug, from requests and from jobs (BR-12). Platform routes cannot leak onto tenant hosts in production. The guard covers `S = P`. |
| D-4 | **Local default `P = S = localhost`**; production refuses `localhost`, IP addresses, and equal or nested domains | `lvh.me` or `nip.io` (need DNS and internet, AC-7.3); `S = shop.localhost` | `*.localhost` resolves offline in current browsers. `S = P` is what Q-2 allows locally. |
| D-5 | **Platform labels `admin`, `app`, `api`, `www` are code constants**, checked before the registry; the rest of the reserved list is data | All reserved words block resolution | AC-5.2 and AC-5.3 need the platform labels to win even against a bad row. AC-6.9 needs other reserved words not to block existing tenants. |
| D-6 | **In-process host cache with TTL 30 s**, with negative entries, bounded | A shared cache key (`t:{id}:…`) with invalidation; no cache | The NFR warm path is ≤ 5 ms with no query. Freshness is ≤ 60 s with the registry TTL (BR-11). Shared invalidation comes with "immediate" suspension (Q-10). |
| D-7 | **Neutral pages are a server view built by `tenancy`**, outside the web group, with translation files | The Inertia `Error` page; `Errors.Render` | No session, Inertia or CSRF runs on the gate's path. Byte-identical bodies (AC-2.2). F-001 DV-10 showed that `Render` cannot hand back framework responses. |
| D-8 | **`CheckName` normalises to lowercase**, then checks format, reserved, taken | Treat uppercase as `invalid` | BR-7 says "in any letter case". `Admin` answers "reserved", which is the more useful answer for AC-6.3 and SIGN-05. |
| D-9 | **`tenants:create` refuses an existing slug as taken** (it stops being idempotent); `tenants:demo` stays idempotent by looking up its fixed slugs first | Keep the rerun as "ready" | AC-6.5 requires the refusal. `tenants:demo` must keep F-001 AC-21.8. A failed `tenants:create` leaves a row, and the developer picks another slug or resets the local database (local only). |
| D-10 | **Concurrency settled by the existing `core_tenants_slug_unique`** | Advisory lock on the name | The database constraint is the only guarantee across processes (AC-6.10). `CheckName` is advisory. |
| D-11 | **Back office without `auth.Authenticate` until ADM-01** | A temporary login route (Q-5 says no) | `Scope` already returns the same `404` to guests and non-members (AC-4.7). |
| D-12 | **Purged tombstones keep the slug during a hold period; COR-16 releases it** by setting the slug to `~<id>` (outside the format) | Release at purge (current `state-machines.md`); hash the slug at purge | Q-8(b) decided. A tombstone that holds the slug needs no new column or code in COR-02, because the availability check counts every row. `state-machines.md` §1.1, T15 and new T15a are aligned in this stage. |
| D-13 | **Tests pin `PLATFORM_DOMAIN=example.com`** | Rewrite every relative test URL | The test client sends relative requests to `example.com`. AC-7.1 and AC-7.4 still use the true storefront default (`localhost`), and AC-7.1 also clears `PLATFORM_DOMAIN`. |

**`state-machines.md` changes made in this stage (flagged for G2):**
- §1.1: `pending_*` → neutral `404`; `provisioning` and `cancelled` → neutral `503` (was "coming soon" and "neutral page"); `purged` → neutral `404` with the subdomain held, then released.
- T15 keeps the slug on the tombstone.
- New T15a "release the subdomain at the end of the hold".
- SM-1 now also asks for the hold period (proposal: 35 days after purge, matching the backup expiry).

**`domain-model.md`:** the `core_tenant_domains` row now says COR-07 (custom hosts only), and the `core_reserved_slugs` row says COR-02.

## 8. Test plan (AC → test)

All feature tests use `tests.New(t, …)`, with `fixture.Option` where a test-only route is needed. Tenants are created with `tenancytest.NewTenant(t, client, tenancytest.Slug("acme"), tenancytest.Named("Acme Shop"), …)`. Hosts are absolute URLs (`http://acme.localhost/…`). "Committed" means F-001's `tenancytest.Committed` mode.

| AC | Test (file / function) | Kind |
|---|---|---|
| AC-1.1 | `tests/feature/storefront_test.go` `TestTheStorefrontHomeShowsTheTenantOfTheHost`: `GET /` on `acme.S` → 200, component `Storefront/Home`, prop `tenant.name` = "Acme Shop". The test-only fixture route `POST /_fixture/storefront-probes` on `acme.S` stores a probe in A's database and none in B's. | feature |
| AC-1.2 | `storefront_test.go` `TestEachTenantHostShowsOnlyItsOwnTenant`: pages for `acme.S` and `beta.S`; neither body contains the other's name or subdomain | feature |
| AC-1.3 | `storefront_test.go` `TestHostMatchingIgnoresCasePortAndTrailingDot`: `ACME.S`, `acme.S:8000` and `acme.S.` → same as AC-1.1 (also pins V-1) | feature |
| AC-1.4 | `storefront_test.go` `TestTrialAndPastDueTenantsAreServed` (subtests per status) | feature |
| AC-1.5 | `storefront_test.go` `TestNestedLabelsAreNotTenantHosts`: `shop.acme.S` → neutral 404, body equal to `nosuch.S` | feature |
| AC-1.6 | `storefront_test.go` `TestAnEndUserSessionStaysOnItsOwnHost`: fixture login on `acme.S`, and the session cookie has no `Domain` attribute (host-only). Requests to `beta.S`, `app.P` and `admin.P` from `client.NewBrowser()` (a browser does not send host-only cookies there) are guests (`AssertGuest`). Then `/_fixture/me` on `acme.S` with the original client is still A's user. A sub-case replays the cookie on `beta.S` and checks that the request is a guest (F-001 `Realm`). See gap G-2 in the stage report. | feature |
| AC-1.7 | `storefront_test.go` `TestAnUnavailableTenantDatabaseDoesNotAffectAnother` (committed): A `Unreachable`, then separately `Behind`, B healthy; concurrent `GET /` on both → A neutral 503, B 200 | feature |
| AC-1.8 | `storefront_test.go` `TestStorefrontRedirectsStayOnTheTenantHost`: fixture storefront route `GET /_fixture/to-home` (registered in the `{tenant}.S` group by the fixture) returns `web.RedirectRoute("storefront.home", "tenant", current.Slug)`. The request carries `X-Forwarded-Host: evil.example`, and the `Location` hostname must be `acme.S`. | feature |
| AC-2.1 | `tests/feature/neutral_pages_test.go` `TestAnUnknownSubdomainGetsTheNeutralNotFoundPage` | feature |
| AC-2.2 | `neutral_pages_test.go` `TestTheNeutralNotFoundPageIsIdenticalForEveryUnknownHost`: bodies of `nosuch.S` and `other.S` are byte-equal and contain no subdomain, no tenant name, no host and no database name | feature |
| AC-2.3 | `neutral_pages_test.go` `TestForeignHostsAndIPAddressesGetTheNeutralNotFoundPage`: `evil.example`, `127.0.0.1`, `[::1]`. No tenant entered: the fixture `Observations`, or a fake `Source` that counts `Acquire` calls, records none. | feature |
| AC-2.4 | `neutral_pages_test.go` `TestAPurgedTenantLooksUnknown`: body equals AC-2.1's | feature |
| AC-2.5 | `neutral_pages_test.go` `TestPendingTenantsLookUnknown`: three subtests, each body equal to AC-2.1's | feature |
| AC-2.6 | `neutral_pages_test.go` `TestTheNeutralNotFoundAnswersJSONClients`: `GetJSON` → 404, `message` equal to the page's message, no tenant detail | feature |
| AC-2.7 | `neutral_pages_test.go` `TestNeutralPagesAreNotIndexed`: both pages carry `X-Robots-Tag: noindex` and `<meta name="robots" content="noindex">`; they also have a `<title>` and exactly one `<h1>` (§7 accessibility) | feature |
| AC-3.1 | `neutral_pages_test.go` `TestASuspendedTenantGetsTheNeutralUnavailablePage`: 503, no "Acme Shop", no `acme` | feature |
| AC-3.2 | `neutral_pages_test.go` `TestProvisioningAndCancelledTenantsAreUnavailable`: each body equals AC-3.1's | feature |
| AC-3.3 | `neutral_pages_test.go` `TestSuspensionAndOutageLookTheSame` (committed: B `Unreachable`): same status and byte-equal bodies | feature |
| AC-3.4 | `neutral_pages_test.go` `TestASuspendedTenantWritesNothing`: `POST /_fixture/storefront-probes` and `POST /anything` on `acme.S` → neutral 503; probe count in A is 0 | feature |
| AC-3.5 | `tests/feature/freshness_test.go` `TestAReactivatedTenantIsServedAgain`: suspended 503 → status set to `active` → `client.Travel(61 * time.Second)` → 200 | feature |
| AC-4.1 | `tests/feature/backoffice_test.go` `TestStaffEnterTheBackOfficeOfTheirTenant`: `ActingAsStaff` on `http://app.example.com/t/acme` → 200, `BackOffice/Home`, `tenant.name` = "Acme Shop"; F-001's fixture route `POST /_fixture/t/acme/probes` on `app.P` stores the probe in A's database, which proves the context | feature |
| AC-4.2 | `backoffice_test.go` `TestStaffOfTwoTenantsSeeEachTenantOnItsOwnPath` | feature |
| AC-4.3 | `backoffice_test.go` `TestStaffWithoutAMembershipGetTheSame404AsAnUnknownTenant`: byte-equal bodies | feature |
| AC-4.4 | `backoffice_test.go` `TestInvitedAndDeactivatedMembershipsLookUnknown` | feature |
| AC-4.5 | `backoffice_test.go` `TestTenantsThatCannotBeEnteredLookUnknown`: five statuses | feature |
| AC-4.6 | `backoffice_test.go` `TestOpenSuspendedAndCancelledTenantsAreEntered`: four statuses → 200 | feature |
| AC-4.7 | `backoffice_test.go` `TestGuestsGetTheSameResponseForAnyTenant`: status and body equal for `acme` and `nosuch` | feature |
| AC-4.8 | `backoffice_test.go` `TestOperatorsNeverEnterABackOffice` | feature |
| AC-4.9 | `backoffice_test.go` `TestTheBackOfficeIsOnlyOnTheBackOfficeHost`: `/t/acme` on `acme.S` and `admin.P` → 404 | feature |
| AC-5.1 | `tests/feature/platform_hosts_test.go` `TestPlatformHostsNeverResolveATenant`: `/` on each of the five hosts → `Welcome`; `/nope` → framework 404 (Inertia `Error`), not the neutral page; no tenant entered | feature |
| AC-5.2 | `platform_hosts_test.go` `TestPlatformHostsWinWhenBothDomainsAreEqual`: Env `S = P = example.com`, a tenant row with slug `app` inserted directly → `app.example.com/` is `Welcome`. A storefront-only fixture path on `app.example.com` → 404 (`tenancy.Storefront`). | feature |
| AC-5.3 | `platform_hosts_test.go` `TestPlatformNamesAreNeverStorefrontHosts`: `S ≠ P`, `admin.S`, `app.S`, `api.S`, `www.S` → neutral 404 (also with a directly inserted `admin` row) | feature |
| AC-6.1 | `tests/feature/tenants_create_test.go` `TestTheCreateCommandRefusesPlatformHostNames`: four names, exit ≠ 0, "reserved", no `core_tenants` row, no database (`core_tenant_databases` count 0) | feature |
| AC-6.2 | `tenants_create_test.go` `TestTheCreateCommandRefusesReservedWords` (`signup`, `mail`, `status`) | feature |
| AC-6.3 | `tenants_create_test.go` `TestTheCreateCommandRefusesReservedNamesInAnyCase` (`Admin`, `ADMIN`) | feature |
| AC-6.4 | `tenants_create_test.go` `TestTheCreateCommandExplainsTheNameFormat`: `ac_me`, `-acme`, `acme-`, 64 characters, `xn--acme`; the message names the format | feature |
| AC-6.5 | `tenants_create_test.go` `TestTheCreateCommandRefusesATakenName`: exit ≠ 0, "taken", A's row unchanged (`updated_at` equal) | feature |
| AC-6.6 | `tests/feature/tenant_names_test.go` `TestTheAvailabilityCheckAnswersEachOutcome`: `acme` taken, `admin` reserved, `Bad_Name` invalid, `newshop` available, each with a non-empty reason; `core_tenants` and `core_reserved_slugs` counts unchanged | feature |
| AC-6.7 | `tenant_names_test.go` `TestAPendingRegistryRowHoldsItsName` (also `purged`, D-12) | feature |
| AC-6.8 | `tenant_names_test.go` `TestANewReservedWordBlocksCreation`: insert a `ReservedSlug` row, then `CreateTenant` → reserved | feature |
| AC-6.9 | `storefront_test.go` `TestASubdomainReservedLaterStillResolves`: tenant `acme`, then a reserved row `acme` → `GET /` on `acme.S` = 200 | feature |
| AC-6.10 | `tenant_names_test.go` `TestConcurrentCreationsOfOneNameStoreExactlyOne`: two goroutines call `CreateTenant` with `db.Concurrent(ctx)` (`database.md#concurrent-work-in-a-transaction`) for three names in turn. Each round: one success, one `taken`, one row. A second sub-case forces the race path: insert inside the same transaction after `CheckName`, then `CreateTenant` maps the unique violation to `taken`. | feature |
| AC-7.1 | `tests/feature/tenants_demo_test.go` `TestTheDemoStorefrontAnswersOnItsLocalHost`: Env clears `PLATFORM_DOMAIN` and `STOREFRONT_DOMAIN` (true local defaults); `tenants:demo` (real databases, `dropDemoDatabases`); `GET http://demo.localhost:8000/` → 200, `tenant.name` "Demo" | feature |
| AC-7.2 | `tenants_demo_test.go` `TestTheDemoCommandPrintsEachTenantsAddresses` and `tenants_create_test.go` `TestTheCreateCommandPrintsTheTenantAddresses` (`APP_URL=http://localhost:8000`): output contains `http://demo.localhost:8000/` and `http://app.localhost:8000/t/demo` | feature |
| AC-7.3 | **Manual check** recorded in `implementation.md` and QA: a fresh clone, `scripts/setup.sh`, then open the printed addresses in Chrome or Firefox on Linux, macOS and Windows with WSL2, offline, with no hosts-file edit (V-5) | manual |
| AC-7.4 | `tests/feature/local_hosts_test.go` `TestTestTenantsResolveByHostWithoutDNS`: a fresh `tenancytest` tenant with a random slug resolves on `<slug>.localhost` under the default test configuration | feature |
| AC-8.1 | `tests/feature/platform_domains_test.go` `TestConfiguredDomainsServeTheStorefrontAndTheBackOffice`: Env `P = platform.example`, `S = shops.example`; `acme.shops.example/` → 200; staff on `app.platform.example/t/acme` → 200 | feature |
| AC-8.2 | `platform_domains_test.go` `TestProductionRefusesToStartWithoutValidDomains`: `laravel.New(opts)` with `opts.Env = config.NewEnv({APP_ENV: production, …})` for each case (missing P, missing S, `localhost`, `S = P`, `S` under `P`); the error names the setting. Plus a unit table on `services.LoadPlatform`. | feature + unit |
| AC-8.3 | `platform_domains_test.go` `TestNonProductionDefaultsToTheLocalDomains`: `LoadPlatform` with no domain variables and `APP_ENV=local` gives `localhost`/`localhost`, no error | unit |
| AC-9.1 | `freshness_test.go` `TestASuspensionTakesEffectWithinAMinute`: 200 → status `suspended` in the registry → `Travel(61s)` → neutral 503 | feature |
| AC-9.2 | `freshness_test.go` `TestLosingTheRightToEnterTakesEffectWithinAMinute`: membership deactivated, and separately tenant moved to `provisioning` → `Travel(61s)` → 404 equal to `/t/nosuch` | feature |
| AC-9.3 | `freshness_test.go` `TestANewTenantIsReachableWithinAMinute`: `newshop.S` neutral 404 (cached) → tenant `newshop` created `active` → `Travel(61s)` → 200, same client and application (no restart) | feature |

Supporting tests:
- `tenancy/hosts_test.go`:
  - `TestHostsClassifyEveryKindOfHost`: a table over BR-3 and BR-4, with `S = P` and `S ≠ P`, IPv4, IPv6, ports, case and trailing dots;
  - `TestTheHostCacheExpiresAndStaysBounded`.
- `neutral_pages_test.go`:
  - `TestARegistryOutageFailsClosed` (BR-13): the central lookup fails → neutral 503 and the error is reported (`AssertReported`, `testing.md`);
  - `TestNeutralPagesFollowTheBrowserLanguage` (Q-11).

## 9. Task breakdown for the developer

Each task includes its tests and leaves `scripts/verify.sh --go` green.

- [x] **T-1 — Platform settings.**
  - `services.Platform`, `LoadPlatform` (validation, production refusals, `SESSION_DOMAIN`), `Services.Platform`, `StorefrontURL`/`BackOfficeURL` helpers.
  - `tests/tests.go` pins `PLATFORM_DOMAIN=example.com`; document the variables in `.env.example`.
  - The `Register` hook in `bootstrap` returns `LoadPlatform`'s error (no routes yet).
  - (AC: AC-8.2, AC-8.3)
- [x] **T-2 — Reserved names and the availability check.**
  - The two central migrations, `CentralTables` entry, `models.ReservedSlug`, factory.
  - `tenancy/names.go` (`CheckName`, `NameCheck`, `CreateTenant`, `PlatformLabels`).
  - (AC: AC-6.6, AC-6.7, AC-6.8, AC-6.10)
- [x] **T-3 — Commands use the shared check.**
  - `tenants:create` calls `CreateTenant` and refuses taken names (D-9); `tenants:demo` creates through `CreateTenant`; both print the addresses.
  - Update `tests/feature/tenants_create_test.go` (the rerun case is now "taken", the uppercase case is now "reserved" or "available").
  - (AC: AC-6.1, AC-6.2, AC-6.3, AC-6.4, AC-6.5, AC-7.2)
- [x] **T-4 — Host classification and lookup.**
  - `tenancy/hosts.go` (`Normalize`, `Hosts`, `Lookup`, cache, `ErrClosedTenant`) with the unit tests of §8.
  - Not wired yet. Basis for AC-1.3, AC-1.5, AC-2.3–2.5, AC-3.1–3.2, AC-5.2, AC-5.3, AC-6.9, AC-9.x; verified by unit tests only.
- [x] **T-5 — Install the gate and migrate the F-001 fixture.**
  - `ResolveHost` changes (§3.3, still answering `web.Abort(404)` / the F-001 503 until T-7).
  - `Register` prepends `ResolveHost{Lookup: hosts.Lookup}` and replaces `TrustHosts`.
  - The fixture drops its own gate.
  - `tenancytest.Slug`, `Named`, `StorefrontURL`; F-001 tests move to `<slug>.localhost`, and suspended-on-host expectations change (§3.8).
  - The full F-001 suite is green.
  - (AC: AC-7.4)
- [x] **T-6 — Surface routes and placeholder pages.**
  - `routes/surfaces.go`; `welcome.Show` moves into the platform groups; `tenancy.Storefront`.
  - `handlers/storefronthome`, `handlers/backofficehome`, `Storefront/Home.tsx`, `BackOffice/Home.tsx`.
  - Fixture test-only routes: `POST /_fixture/storefront-probes` (no domain, bound by the gate) and `GET /_fixture/to-home` in the `{tenant}.S` group (the fixture reads `services.LoadPlatform(app.Env())` in its `Register` wrapper).
  - `go run . route:list --middleware` shows every new route in its domain group with `Scope` or `Storefront`.
  - (AC: AC-1.1, AC-1.2, AC-1.3, AC-1.4, AC-1.5, AC-1.8, AC-4.1–AC-4.9, AC-5.1, AC-5.2, AC-5.3, AC-6.9, AC-8.1)
- [x] **T-7 — Neutral pages.**
  - `resources/views/neutral.html`, `resources/lang/{en,vi}.json` + `resources.Lang`, `tenancy/neutral.go`.
  - `ResolveHost` and `serve` use them; BR-13 reporting.
  - (AC: AC-1.7, AC-2.1–AC-2.7, AC-3.1–AC-3.4)
- [x] **T-8 — Session isolation and freshness.**
  - The AC-1.6 test (cookie host-only assertion, per-host browsers).
  - `freshness_test.go`.
  - (AC: AC-1.6, AC-3.5, AC-9.1, AC-9.2, AC-9.3)
- [x] **T-9 — Local development path.**
  - `scripts/setup.sh` prints the demo addresses (from `tenants:demo`).
  - README "Local development" section: `*.localhost`, supported browsers, WSL2 note.
  - The AC-7.1 test, then run the AC-7.3 manual check (V-5) and record it in `implementation.md`.
  - (AC: AC-7.1, AC-7.3)

## 10. Approval
- [x] Approved by the tech lead (set `status: approved`) on 2026-12-03. The decision covers ADR-0011 and the `state-machines.md` and `domain-model.md` alignment (D-12, §7).
