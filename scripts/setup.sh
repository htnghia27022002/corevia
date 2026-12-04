#!/usr/bin/env bash
# One-time local setup: dependencies, .env, migrations and the demo tenants. Needs Go 1.27+,
# Node 22+ and PostgreSQL at DATABASE_URL, as a user with CREATEDB and CREATEROLE (the default
# postgres superuser works). Safe to rerun.
set -euo pipefail
cd "$(dirname "$0")/.."

go mod download
npm ci --no-audit --no-fund
[ -f .env ] || go run . key:generate
go run . migrate --force

# Master key of the demo tenants' derived database passwords (ADR-0008 §2.1)...
if ! grep -q '^TENANT_DB_SECRET_V1=.' .env; then
  secret=$(head -c 32 /dev/urandom | base64)
  if grep -q '^TENANT_DB_SECRET_V1=' .env; then
    sed -i.bak "s|^TENANT_DB_SECRET_V1=.*|TENANT_DB_SECRET_V1=$secret|" .env && rm -f .env.bak
  else
    printf '\nTENANT_DB_SECRET_V1=%s\n' "$secret" >> .env
  fi
fi
# Lists each demo tenant's storefront and back-office address (F-002 AC-7.2)...
go run . tenants:demo
echo "Setup done. Start everything with: laravel dev   (or: npm run dev), then open the addresses above."
echo "The platform itself (Welcome page) is at http://localhost:8000. See README, Local development."
