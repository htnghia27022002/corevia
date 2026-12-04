# ADR-0011: Host resolution and surface routing

**Status:** Accepted (written with F-002 / COR-02, 2026-12-03; accepted at G2 by the tech lead on 2026-12-03)
**Date:** 2026-12-03
**Deciders:** tech lead (G2 of F-002), product owner informed (Q-2, Q-8, Q-12 of F-002)
**Related:** ADR-0004 §3 (tenant resolution, still valid), ADR-0007 (control plane, domain map, §5.5 host plan), ADR-0008 §2.3 (entry points), `domain-model.md` §3.1, `state-machines.md` §1, F-002 `requirements.md` and `architecture.md`.
**Amends:** ADR-0004 §3 (storefront lookup and trusted hosts), ADR-0008 §2.3 (the storefront row of the entry-point table), `domain-model.md` (`core_tenant_domains` release), `state-machines.md` §1.1 and T15 (purged subdomain hold).

## Context

COR-02 is the first feature that serves real traffic on more than one host. Every later storefront, learner-area and back-office feature (SF, CMS, LRN, ADM, CUS) and the control plane (COR-03) will copy what it does: where host-dependent routes are registered, how a host becomes a tenant, which hosts are refused, and how domains are configured per environment. These choices therefore affect more than one feature.

Forces:
- The platform domain (`P`: `admin.`, `app.`, `api.`, `www.`, apex) and the storefront domain (`S`: `<subdomain>.S`) are separate registrable domains in production (ADR-0007 domain map, F-002 Q-2), both are configuration (Q-3, Q28 still open), and they may be equal on a developer machine.
- `routes.Web(route, cfg)` receives only `*config.Config`, which has no field for application settings (`go doc go.laravel.com/config Config`). Domain groups (`routing.md#domain-routing`) need the domain names when routes are registered.
- `Options.Register` receives a `*laravel.Registrar` with `Env()`, `Web(...)` and `Middleware(...)`, and "receives the test environment in tests" (`go doc go.laravel.com Options`, `packages.md`).
- The router (v0.1.1, `routing/pattern.go`, `routing/table.go`) lowercases the host and drops the port before matching domains, tries matching domain groups by ascending parameter count, and then falls through to routes without a domain. The guides say only that domain routes take precedence (`routing.md#domain-routing`). This is recorded as verification item V-1 below.
- The test client sends relative requests to `example.com` (`httptest.NewRequest`, used by `webtest`).
- ADR-0008 §2.3 and `domain-model.md` assumed a `core_tenant_domains` row per subdomain, keyed by the full host.

## Decision

### 1. Two configured domains

- `PLATFORM_DOMAIN` and `STOREFRONT_DOMAIN`, read by one function `services.LoadPlatform(env)` from `services.New` (for commands and handlers) and from `bootstrap`'s `Register` (for routes and middleware).
- Outside production both default to `localhost`. Browsers resolve `*.localhost` to the loopback address without DNS (RFC 6761), so `acme.localhost:8000` and `app.localhost:8000/t/acme` work with no hosts-file edit.
- In production the application refuses to start, naming the setting, when either domain is missing, is `localhost` or under it, is an IP address, or when the two are equal or one is under the other. `SESSION_DOMAIN` must be empty in every environment (host-only cookies, ADR-0004 §3).
- The test environment (`tests/tests.go`) pins `PLATFORM_DOMAIN=example.com`, the test client's default host, so relative test requests are platform requests. `STOREFRONT_DOMAIN` keeps its local default.

### 2. The host gate: `tenancy.ResolveHost` with the registry lookup

`tenancy.ResolveHost` is prepended to the global middleware, so it runs before `TrustHosts`, the session and routing. The `/up` health route runs before any middleware and is unaffected (`routing.md#the-health-route`). Its lookup classifies the normalised host (lowercase, no port, no trailing dot) in this order (F-002 BR-3):
1. `P`, `admin.P`, `app.P`, `api.P`, `www.P` → platform host: passed through untouched. The four labels are code constants, not data.
2. `<label>.S`, with exactly one label that is not one of the four platform labels → the tenant whose **registry slug** is the label (`core_tenants.slug`, unique). The tenant's status decides the outcome (F-002 BR-4).
3. Anything else (unknown host, IP address, nested labels, the bare `S`) → neutral not-found page.

There are **no `core_tenant_domains` rows for subdomains**. A tenant's subdomain is its slug (F-002 BR-1). Storing `acme.<S>` as data would tie rows to one environment's `STOREFRONT_DOMAIN` and duplicate the slug. COR-07 creates `core_tenant_domains` for custom hosts only, and adds step 2b, "a registered custom host → its tenant", after step 2.

`TrustHosts` is replaced with `P`, `*.P` and `*.S`. It only sees hosts that the gate let through, so it stays as defence in depth. COR-07 widens it when custom domains arrive.

### 3. Every web route belongs to a surface group

Host-dependent routes are registered from `Options.Register` with `app.Web(routes.Surfaces(platform))`:
- **Platform groups**: `route.Domain(h)` for each platform host. `app.P` also holds the back office under `/t/{tenant}` behind `tenancy.Scope`. COR-03 adds its routes to the `admin.P` group.
- **Storefront group**: `route.Domain("{tenant}." + S)` with the route-group middleware `tenancy.Storefront`, which answers `404` unless the request is bound to a tenant whose slug is the `{tenant}` value. When `S = P` (development), the router can reach storefront routes on a platform host (fall-through, V-1), and this guard refuses them.
- Routes without a domain answer on **every** host, including tenant hosts. Only the fallback and test fixtures may stay there. `routes/api.go` is unchanged until INT-06 moves the API to `api.P`.

Storefront links are built with `urls.Route(ctx, name, "tenant", slug)` from the current tenant's slug, never from request headers (F-002 BR-12). A job can therefore build them too.

### 4. Neutral pages are Core responses

Unknown and closed hosts get one of two responses built by `tenancy` before the web group runs: not found (`404`) or temporarily unavailable (`503`). They are identical for every tenant. They are a server-rendered view (`resources/views/neutral.html`), not Inertia, because no session or Inertia middleware runs for them. They carry `noindex`, contain no link and no tenant detail, and render as JSON for JSON clients. Their copy comes from translation files keyed by English identifiers (`resources/lang/<locale>.json`). These files are the interim mechanism until the localisation ADR and PLT-05, which may move them.

### 5. A purged tenant holds its subdomain for a period

F-002 Q-8(b): the `purged` tombstone keeps its slug, so the name stays taken and the host answers the neutral not-found page. When the hold ends, COR-16 releases the name by replacing the slug with a value outside the subdomain format (`~<tenant id>`). This changes `state-machines.md` T15 ("releases the domains … slug hash") and adds T15a.

## Options considered

### Option A: Slug lookup plus surface groups from `Register` (chosen)
| Dimension | Assessment |
|---|---|
| Complexity | Low. One indexed query on `core_tenants`, one in-process cache, no new table |
| Cost | None |
| Scalability | Per-process cache with a TTL. Shared invalidation can be added later (Q-10) |
| Team familiarity | Uses documented `Register`, `Domain`, `Global.Prepend` |

**Pros:** no duplicated host data, environment-independent registry, correct absolute storefront URLs from jobs. **Cons:** relies on router fall-through and normalisation that only the source documents (V-1). Routes live in two registration functions.

### Option B: `core_tenant_domains` rows for every subdomain (ADR-0008 §2.3 as written)
**Pros:** one lookup path for subdomains and custom domains. **Cons:** full hosts in data change with `STOREFRONT_DOMAIN` (staging placeholder → real domain, local copies). The subdomain duplicates the slug, so they can drift. More writes in provisioning. **Rejected for now;** COR-07 can still move subdomains into the table if custom-domain work shows a benefit.

### Option C: Host-agnostic routes, with handlers that switch on the bound tenant
**Pros:** no domain names needed when routes are registered. **Cons:** every platform route (COR-03 console, signup) answers on tenant hosts, and every handler must check the surface. **Rejected.**

## Trade-off analysis

Option A keeps the hot path to an in-process cache hit, or one central query on an indexed column. Unknown hosts never touch a tenant database. The price is a dependency on router behaviour that the guides do not state. F-002's tests pin that behaviour, so a framework upgrade that changes it fails loudly. Registering routes in `Register` is unusual but documented, and it is the only documented hook that both sees the test environment and can add routes.

## Consequences

- Easier: every later feature adds its routes to a named surface group and never handles hosts. The availability check and the reserved list are shared by provisioning (COR-05) and signup (SIGN-05).
- Harder: a developer who adds a route without a domain exposes it on every host. The review checklist must catch this, and a route guard in `tests/architecture` is a cheap follow-up.
- Every request on a tenant host, including static files that reach the app, runs inside the tenant's request transaction (F-001 D-7). Production serves assets from the CDN (overview, Stack).
- Revisit:
  - COR-07: `core_tenant_domains` for custom hosts, TLS, and widening `TrustHosts`.
  - COR-25: `www.P` becomes the house tenant's custom domain (ADR-0007 §5.5), which reverses rule 1 for `www.`. COR-25 must change the platform-label list and the `www.P` group together.
  - INT-06: move `routes/api.go` onto `api.P`.
  - Q-10: an "immediate" operator suspension needs a shared invalidation of the host cache.

## Verification items

| # | Item | Fallback |
|---|---|---|
| V-1 | The router lowercases hosts, ignores the port, tries domain groups by ascending parameter count and falls through to routes without a domain; two `Domain` calls with the same pattern share one host (read in `routing/pattern.go` and `routing/table.go`, v0.1.1; not in the guides). This also answers ADR-0007 C6 (yes, non-matching paths fall through). | `ResolveHost` already rewrites `r.Host` to the normalised host. If fall-through stops, give each surface its own fallback. |
| V-2 | `Registrar.Web` and `Registrar.Middleware` called from `Options.Register` coexist with `Options.Routes.Web` and `Options.Middleware`, and `Global.Prepend` puts `ResolveHost` before `TrustHosts` | A `laravel.Package` named `surfaces` with the same `Register` body (`packages.md`) |
| V-3 | `urls.Route` for a route in the storefront domain group keeps the request's scheme and port (`:8000` locally) | A `services.Platform.StorefrontURL(slug, path)` helper based on `APP_URL`'s scheme and port |
| V-4 | `view.Render(r, ...)` works from a global middleware, before the web group | Execute the embedded template with `html/template` directly |
| V-5 | `*.localhost` opens on Chrome, Edge and Firefox on Linux, macOS and Windows with WSL2 (localhost forwarding), and the Vite dev server accepts `*.localhost` origins (F-002 AC-7.3, manual) | Document the browsers that work. No hosts-file fallback is allowed (AC-7.3). |

## Action items

1. [ ] F-002: implement §1 to §4 (`docs/features/F-002-tenant-resolution/architecture.md`).
2. [ ] COR-16: implement the slug hold and release (§5, `state-machines.md` T15a) and get the hold period confirmed (SM-1).
3. [ ] COR-07, COR-25, INT-06: apply the "Revisit" items above.
4. [ ] Follow-up (any feature): a `tests/architecture` guard that fails on a web route without a domain, other than the fallback.
