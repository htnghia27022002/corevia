#!/usr/bin/env bash
# Role-refusal suite (F-001 §10, C-1): creates the non-superuser roles and the corevia_roles central
# database with scripts/ci/roles.sql, migrates it as central_migrator, then runs tests/roles as
# app_central. Needs a superuser at ROLES_ADMIN_URL (default: DATABASE_URL, then .env's).
set -euo pipefail
cd "$(dirname "$0")/../.."

admin=${ROLES_ADMIN_URL:-${DATABASE_URL:-$(sed -n "s/^DATABASE_URL=['\"]\{0,1\}\([^'\"]*\)['\"]\{0,1\}$/\1/p" .env 2>/dev/null | head -n1)}}
if [ -z "$admin" ]; then
  echo "roles: set ROLES_ADMIN_URL or DATABASE_URL to a superuser URL"; exit 1
fi
server=$(printf '%s' "$admin" | sed -E 's#^[a-z]+://[^@]*@([^/?]+).*#\1#')

secret() { head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n'; }
app=$(secret) central=$(secret) migrator=$(secret) provisioner=$(secret)

PGOPTIONS="-c client_min_messages=warning" psql "$admin" -q -X \
  -v app_password="$app" -v central_password="$central" \
  -v migrator_password="$migrator" -v provisioner_password="$provisioner" \
  -f scripts/ci/roles.sql >/dev/null

DATABASE_URL="postgres://central_migrator:$central@$server/corevia_roles" go run . migrate --force -q

DATABASE_URL="postgres://app_central:$app@$server/corevia_roles" \
TENANT_PROVISIONER_URL="postgres://tenant_provisioner:$provisioner@$server/postgres" \
TENANT_MIGRATOR_USER=tenant_migrator TENANT_MIGRATOR_PASSWORD="$migrator" \
TENANT_DB_SECRET_V1="$(secret)" \
  go test -count=1 -tags roles ./tests/roles/...
