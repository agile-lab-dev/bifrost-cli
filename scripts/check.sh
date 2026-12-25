#!/usr/bin/env bash
# Fast quality gates. --fix rewrites formatting.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off

if [[ "${1:-}" == "--fix" ]]; then
  gofmt -w main.go internal
fi
unformatted=$(gofmt -l main.go internal)
if [[ -n "$unformatted" ]]; then
  printf 'gofmt needed:\n%s\n' "$unformatted" >&2
  exit 1
fi
go mod tidy -diff

scripts/fetch-openapi.sh
go vet ./...
go test ./...
