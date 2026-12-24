#!/usr/bin/env bash
# Every quality gate: check.sh plus the slow ones.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off

scripts/check.sh
go test -race -shuffle=on ./...
scripts/build.sh
uv run --no-project --python '>=3.11' scripts/testconfigure.py

# The caller's git config (format.pretty) can leave gitleaks with no commits to scan.
GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
  go run github.com/zricethezav/gitleaks/v8@v8.30.1 git --redact --no-banner .

licenses=MIT,MIT-0,BSD-2-Clause,BSD-3-Clause,Apache-2.0,ISC,PSF-2.0,Unlicense,MPL-2.0
for os in linux darwin windows; do
  go run -exec "env GOOS=$os" golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
  go run -exec "env GOOS=$os" github.com/google/go-licenses/v2@v2.0.1 check ./... --allowed_licenses="$licenses"
done
