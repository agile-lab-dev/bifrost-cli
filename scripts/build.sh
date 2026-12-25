#!/usr/bin/env bash
# Downloads the OpenAPI document, regenerates the catalog and builds bin/bifrost.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off

scripts/fetch-openapi.sh
go generate ./internal/operations
go build -trimpath -ldflags "-X main.version=$(scripts/version.sh) -X main.commit=$(git rev-parse --short HEAD)" -o bin/bifrost .
