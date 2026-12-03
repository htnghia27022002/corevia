#!/usr/bin/env bash
# Quality gate used by developers, agents and CI. Fails on the first broken check.
#   scripts/verify.sh          full gate (Go + frontend)
#   scripts/verify.sh --go     Go checks only
set -euo pipefail
cd "$(dirname "$0")/.."

step() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }

step "gofmt"
unformatted=$(gofmt -l . | grep -v '^node_modules/' || true)
if [ -n "$unformatted" ]; then
  echo "These files need gofmt -w:"; echo "$unformatted"; exit 1
fi

step "go vet"
go vet ./...

step "go build"
go build -o /dev/null .

step "go test"
go test -count=1 ./...

if [ "${1:-}" != "--go" ]; then
  step "frontend types"
  npm run --silent types:check
  step "frontend lint/format"
  npm run --silent check
  step "frontend build"
  npm run --silent build >/dev/null
fi

printf '\n\033[1;32mAll checks passed.\033[0m\n'
