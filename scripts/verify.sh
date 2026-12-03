#!/usr/bin/env bash
# Quality gate used by developers, agents and CI. Fails on the first broken check.
#   scripts/verify.sh               full gate (Go, isolation roles, frontend)
#   scripts/verify.sh --go          Go checks only (still with the isolation roles suite)
#   scripts/verify.sh --skip-roles  skip the isolation roles suite (local escape hatch; CI never skips it)
set -euo pipefail
cd "$(dirname "$0")/.."

go_only=false
skip_roles=false
for arg in "$@"; do
  case "$arg" in
    --go) go_only=true ;;
    --skip-roles) skip_roles=true ;;
    *) echo "unknown option: $arg"; exit 2 ;;
  esac
done

step() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }

step "gofmt"
unformatted=$(gofmt -l . | grep -v '^node_modules/' || true)
if [ -n "$unformatted" ]; then
  echo "These files need gofmt -w:"; echo "$unformatted"; exit 1
fi

step "go vet"
go vet ./...
go vet -tags roles ./tests/roles/...

step "go build"
go build -o /dev/null .

step "isolation guards"
go test -count=1 ./tests/architecture/...

step "go test"
go test -count=1 ./...

if [ "$skip_roles" = true ]; then
  printf '\n\033[1;33m!!! isolation roles SKIPPED (--skip-roles): role refusal (AC-4.4, AC-4.8) is unverified on this machine. CI runs it.\033[0m\n'
else
  step "isolation roles"
  scripts/ci/roles.sh
fi

if [ "$go_only" != true ]; then
  step "frontend types"
  npm run --silent types:check
  step "frontend lint/format"
  npm run --silent check
  step "frontend build"
  npm run --silent build >/dev/null
fi

printf '\n\033[1;32mAll checks passed.\033[0m\n'
