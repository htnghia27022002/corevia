# Corevia

Corevia is a multi-tenant, modular business SaaS platform: Commerce, CMS, Learning and Assessment first, then CRM, TMS and Ticketing. It is built with [Laravel Go](https://laravel.com/go) (beta), Inertia, React, TypeScript and Tailwind, on PostgreSQL.

## Requirements

- Go 1.27+ (pinned via `toolchain` in `go.mod`)
- Node.js 22+
- PostgreSQL 16 (or SQLite/MySQL, see `docs/architecture/overview.md`)
- Optional: the [Laravel CLI](https://laravel.com/go/docs/installation) for `laravel dev` / `laravel <command>`

## Getting started

```sh
scripts/setup.sh        # Go modules, npm packages, .env + APP_KEY, migrations
npm run dev             # server + queue worker + Vite (or: laravel dev)
```

Open http://localhost:8000. Run console commands with `go run . <command>`, for example `go run . route:list`.

`DATABASE_URL` in `.env` defaults to `postgres://postgres:postgres@127.0.0.1/corevia`.

## Local development

Every request is routed by its host (ADR-0011). Locally both `PLATFORM_DOMAIN` and `STOREFRONT_DOMAIN` default to `localhost`, so:

| Address | What |
|---|---|
| http://localhost:8000 | Platform hosts (`localhost`, `admin.`, `app.`, `api.`, `www.localhost`): today the Welcome page |
| http://demo.localhost:8000 | The `demo` tenant's storefront (`<tenant subdomain>.localhost`) |
| http://app.localhost:8000/t/demo | The `demo` tenant's back office (needs a staff sign-in, which arrives with ADM-01) |

`scripts/setup.sh` and `go run . tenants:demo` print these addresses for every demo tenant, and `go run . tenants:create --slug <name>` prints them for a new tenant. Names are checked against the reserved list (`admin`, `app`, `signup`…) and must be free.

- Browsers resolve `*.localhost` to your own machine without DNS, a hosts-file entry or an internet connection (RFC 6761). Current Chrome, Edge and Firefox do this on Linux, macOS and Windows.
- Windows with WSL2: run the server inside WSL2 and open the address in the Windows browser. WSL2's localhost forwarding (on by default) reaches it.
- `127.0.0.1:8000` and other IP addresses are not platform hosts: they get the neutral "Page not found" page. Use `localhost`.
- An unknown subdomain (`nosuch.localhost:8000`) answers the neutral "Page not found" page, and a suspended tenant answers "Temporarily unavailable".
- The Vite dev server accepts `*.localhost` origins by default.

## Quality gate

```sh
scripts/verify.sh       # gofmt, go vet, go build, go test, tsc, lint, frontend build
```

CI (`.github/workflows/ci.yml`) runs the same script against PostgreSQL.

## How we work

Features flow through **Requirements → Architecture → Development → Review → QA**. Each stage is run by a dedicated Claude Code agent, and humans approve at two gates. Start with [`docs/README.md`](docs/README.md).

| Path | What |
|---|---|
| `AGENTS.md` / `CLAUDE.md` | Rules for coding agents (layout, commands, conventions, English-only rule) |
| `.claude/agents/` | Role agents: product-manager, business-analyst, tech-architect, developer, code-reviewer, qa-engineer |
| `.claude/skills/` | Workflow skills (`/feature`, `/requirements`, `/architecture`, `/develop`, `/review`, `/qa`), Laravel Go skills, vendored product/engineering skills |
| `docs/` | Product vision, architecture and ADRs, per-feature stage docs, templates |

All repository content is in English. See [ADR-0003](docs/architecture/adr/0003-english-only.md).
