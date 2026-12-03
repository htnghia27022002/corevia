# Architecture overview

## Stack
| Layer | Technology |
|---|---|
| Backend | Laravel Go (`go.laravel.com` v0.1.x, beta), Go 1.27, `net/http` |
| Frontend | Inertia v3, React 19, TypeScript, Tailwind v4, Vite Plus |
| Database | PostgreSQL (default). Tests use `<db>_test_N` copies created by `RefreshDatabase` |
| Cache / queue / session | Database drivers by default. Can switch to Redis via `.env` |
| Real-time | Reverb (WebSockets), Inertia live props |

## Layout (framework conventions, see `AGENTS.md`)
`bootstrap/` (wiring) · `routes/` · `handlers/<resource>/` · `models/` · `actions/` (reusable logic) · `jobs/` · `events/` + `listeners/` · `database/{migrations,factories,seeders}` · `resources/js/pages/` · `tests/feature/`

## Principles
1. **Read the version-matched docs before writing code** (`docs-path.sh`). Never guess APIs from Laravel PHP.
2. Lean, resource-oriented CRUD handlers. Non-CRUD operations become sub-resources.
3. No speculative abstractions (repositories, service interfaces…) without a real second caller.
4. Store money as integers in minor units. Never use floats.
5. Every order or payment state change is idempotent and runs in a transaction or a durable workflow.
6. Migrations are forward-only.
7. English only for all repository content (code, identifiers, comments, docs, commits).

## ADRs
| # | Decision | Status |
|---|---|---|
| [0001](adr/0001-laravel-go-stack.md) | Laravel Go + Inertia React + PostgreSQL | accepted |
| [0002](adr/0002-agent-delivery-workflow.md) | Four-stage agent workflow with approval gates | accepted |
| [0003](adr/0003-english-only.md) | English-only repository content | accepted |
