#!/usr/bin/env bash
# Fast quality gates. --fix rewrites formatting.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off

lint=github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
if [[ "${1:-}" == "--fix" ]]; then
  go run "$lint" fmt
fi
go mod tidy -diff

scripts/fetch-openapi.sh
go run "$lint" run --allow-parallel-runners
go test ./...
