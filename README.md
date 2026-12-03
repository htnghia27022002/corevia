# Corevia

Corevia (code name `ecom`) is a multi-tenant, modular business SaaS platform: Commerce, CMS, Learning and Assessment first, then CRM, TMS and Ticketing. It is built with [Laravel Go](https://laravel.com/go) (beta), Inertia, React, TypeScript and Tailwind, on PostgreSQL.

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

Open http://127.0.0.1:8000. Run console commands with `go run . <command>`, for example `go run . route:list`.

`DATABASE_URL` in `.env` defaults to `postgres://postgres:postgres@127.0.0.1/ecom`.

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
