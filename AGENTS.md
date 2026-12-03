# Ecom — Laravel for Go Application

Ecom is an online store built as a full-stack Laravel for Go application with an Inertia + React + TypeScript + Tailwind frontend.

## Language Rule (mandatory)

**Everything committed to this repository is written in English.** This includes:
- source code, identifiers, and file, package and route names;
- comments;
- documentation, feature docs and ADRs;
- test names, log and error messages;
- commit messages, branch names, PR titles and descriptions.

Apply this even when the request or conversation is in another language. Translate the intent into English before writing. Shopper-facing UI copy goes through translation files keyed by English identifiers. See `docs/architecture/adr/0003-english-only.md`.

## Delivery Workflow

Features go through Requirements → Architecture → Development → Review → QA. Each stage is owned by a role agent and produces one doc under `docs/features/<ID>/`. Humans approve at G1 (requirements) and G2 (architecture). Read `docs/README.md` before starting feature work.

- Orchestrate with the `feature` skill (`/feature <idea>` or `/feature F-NNN`).
- Role agents live in `.claude/agents/`: `product-manager`, `business-analyst`, `tech-architect`, `developer`, `code-reviewer`, `qa-engineer`.
- Stage skills live in `.claude/skills/`: `requirements`, `architecture`, `develop`, `review`, `qa`. Templates are in `docs/templates/`. Vendored third-party skills are listed in `.claude/third_party/README.md`.
- Architecture principles and ADRs: `docs/architecture/`. Product vision and glossary: `docs/product/`.
- Never implement a feature whose `architecture.md` is not `status: approved`. Trivial fixes may skip stages 1–2.

## Project Layout

- `bootstrap/app.go` — Application options (`bootstrap.Options()`), routes, middleware, database drivers, migrations, seeders, commands, schedule, listeners, jobs, and services.
- `routes/` — Route definitions (`web.go`, `api.go`, `channels.go`).
- `handlers/` — Request handler packages organized by resource.
- `models/` — Database models (and `CurrentUser`).
- `services/` — Application services built in `services.New` and accessed via `services.From(ctx)`.
- `commands/` — Console commands and scheduled tasks.
- `jobs/` — Queued jobs.
- `events/` & `listeners/` — Application events and listeners.
- `database/` — Migrations, seeders, and factories.
- `resources/js/pages/` — Inertia React page components.
- `tests/feature/` — Feature and direct component tests using `tests.New(t)`.

## Commands

- Full quality gate (run before handing off any change): `scripts/verify.sh` (`--go` for Go checks only)
- First-time setup: `scripts/setup.sh` (needs PostgreSQL at `DATABASE_URL`)

- Run tests: `go test ./...` (filter by name, e.g. `go test ./tests/feature -run Posts`)
- Run app commands: `laravel <command>` (e.g. `laravel route:list`, `laravel list`, `laravel migrate`), or `go run . <command>` if the `laravel` CLI is not installed
- Vet Go: `go vet ./...`
- Format Go: `gofmt -w .`
- Typecheck frontend: `npm run types:check`
- Lint/format frontend: `npm run check` / `npm run check:fix`
- Build frontend assets: `npm run build` (or `npm run build:ssr` for SSR)

## Conventions

- Store money as integers in minor units, never floats. Order and payment state changes must be idempotent and transactional (or run in a durable workflow).

- Check the installed framework docs first. Never guess Laravel for Go APIs from Laravel PHP or other Go frameworks—use the `writing-laravel-go-apps` skill to locate and read the exact Markdown docs for the installed `go.laravel.com` version.
- Check sibling files before adding new code and match the application's existing patterns. Be disciplined about creating new folders—organize cleanly by domain, keep a model's authorization policy alongside the model (or in `policies/` if the project uses one), and group small sets of events or listeners together rather than splitting every type into its own file.
- Keep handlers lean and resource-oriented, using standard CRUD actions (`Index`, `Show`, `Create`, `Store`, `Edit`, `Update`, `Destroy`). When an operation doesn't fit those verbs, create a focused sub-resource handler package rather than adding custom verb functions to an existing resource.
- Write expressive, direct, idiomatic Go. Favor clear domain names, short cohesive functions, and shallow structure over layers of indirection (no speculative repositories or abstract wrappers). Use comments sparingly—only for a non-obvious *why*, never to narrate what the code does.
- Keep tests straightforward and focused on app behavior. Write HTTP feature tests (`client.Get`, `client.Post`, etc.) with subsystem fakes (`queuetest.New`, `mailtest.New`, etc.), and test jobs, listeners, and scheduled logic directly in their own test files. Verify changes with real tests rather than throwaway scripts, and do not test framework behavior itself.

## Skills

Load the relevant skill under `.agents/skills/` when working on these areas:

- `writing-laravel-go-apps` — Locating version-matched framework docs, application structure, resource handlers, action functions, and Go style.
- `database-and-models` — Models, queries, relationships, forward-only migrations, schema builder, and factories.
- `validation-and-input` — Typed request bodies (`r.Validate`), query structs (`r.Query`), `validation.For` rules, and custom rules.
- `auth-and-authorization` — Session/request authentication, `models.CurrentUser`, `auth.Ability` policies, and permission checks.
- `queues-and-workflows` — Queued jobs, durable workflows, events, listeners, and scheduled tasks.
- `testing-laravel-go-apps` — Writing feature tests, database/factory/seeder setup, faking subsystems, and testing jobs and scheduled code directly.
- `inertia-frontend` — Building Inertia v3 + React + TypeScript pages, forms, shared props, and Vite Plus assets.
