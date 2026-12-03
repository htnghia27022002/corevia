#!/usr/bin/env bash
# One-time local setup: dependencies, .env, migrations. Needs Go 1.27+, Node 22+ and a
# reachable database at DATABASE_URL (PostgreSQL by default).
set -euo pipefail
cd "$(dirname "$0")/.."

go mod download
npm ci --no-audit --no-fund
[ -f .env ] || go run . key:generate
go run . migrate --force
echo "Setup done. Start everything with: laravel dev   (or: npm run dev)"
