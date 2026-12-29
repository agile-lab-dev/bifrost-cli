#!/usr/bin/env bash
# Every quality gate: check.sh plus the slow ones.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off

scripts/check.sh
go test -race -shuffle=on ./...
scripts/build.sh
uv run --no-project --python '>=3.11' scripts/testconfigure.py
uv run --no-project --python '>=3.11' scripts/testinstall.py

# The caller's git config (format.pretty) can leave gitleaks with no commits to scan.
# When git writes a warning or error, gitleaks can skip commits and still exit 0.
if ! log=$(GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 \
  go run github.com/zricethezav/gitleaks/v8@v8.30.1 git --redact --no-banner . 2>&1) ||
  [[ $log == *'stderr is not empty'* ]]; then
  printf '%s\ngitleaks: leaks found or scan incomplete\n' "$log" >&2
  exit 1
fi
printf '%s\n' "$log" >&2

lint=github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
licenses=MIT,MIT-0,BSD-2-Clause,BSD-3-Clause,Apache-2.0,ISC,PSF-2.0,Unlicense,MPL-2.0
for os in linux darwin windows; do
  go run -exec "env GOOS=$os" "$lint" run --allow-parallel-runners
  # deadcode exits 0 even with findings.
  # Without -test, deadcode measures production reachability only, so a
  # function kept alive just by its own tests is reported. Every finding
  # must be wired or deleted (ADR-0002: no accepted findings).
  # internal/testenv is declared test-only by docs/ARCHITECTURE.md
  # § Dependencies, and the architecture test holds that rule, so it is
  # filtered here. Nothing else is filtered.
  raw=$(go run -exec "env GOOS=$os" golang.org/x/tools/cmd/deadcode@v0.54.0 ./...)
  dead=$(printf '%s\n' "$raw" | grep -v 'internal/testenv/' || true)
  if [[ -n $dead ]]; then
    printf 'dead code (%s):\n%s\n' "$os" "$dead" >&2
    exit 1
  fi
  go run -exec "env GOOS=$os" golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
  go run -exec "env GOOS=$os" github.com/google/go-licenses/v2@v2.0.1 check ./... --allowed_licenses="$licenses"
done
