# ADR-0001: Laravel Go + Inertia React + PostgreSQL

- Status: accepted
- Date: 2026-12-03

## Context
Ecom is a new project that needs a productive full-stack framework with queues, durable workflows for orders, and real-time updates.

## Decision
Start from the official `laravel/go` skeleton (go.laravel.com v0.1.1), with an Inertia + React + TypeScript frontend and PostgreSQL.

## Options considered
- Laravel PHP: more mature ecosystem, but lower throughput and weaker concurrency. Not chosen, per project direction.
- Goravel: a community framework, not an official Laravel product.

## Consequences
- Positive: a single binary, built-in goroutines and durable workflows, fast tests, bundled agent skills and version-matched docs.
- Negative: the framework is in **beta**, so APIs may change before 1.0. The version is pinned in `go.mod`. Read the changelog before upgrading.

See also: ADR-0004 (multi-tenant SaaS), ADR-0005 (modular monolith), ADR-0006 (deployment and per-module scaling). The single binary now runs in several process roles.
