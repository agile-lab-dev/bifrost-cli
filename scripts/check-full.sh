#!/usr/bin/env bash
# Every quality gate: check.sh plus the slow ones.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off

scripts/check.sh
go test -race ./...
scripts/build.sh
uv run --no-project --python '>=3.11' scripts/testconfigure.py
