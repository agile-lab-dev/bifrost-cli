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

# Non-test Go files stay within 500 lines. Generated files are exempt.
# Assigned first: set -e does not see git fail inside a process substitution.
files=$(git -c core.quotePath=off ls-files --cached --others --exclude-standard '*.go' ':!*_test.go')
long=
while IFS= read -r file; do
  [[ -f $file ]] || continue
  grep -q '^// Code generated .* DO NOT EDIT\.$' "$file" && continue
  lines=$(awk 'END { print NR }' <"$file") # awk reads a name like a=b.go as an assignment
  ((lines <= 500)) || long+="  $file: $lines lines"$'\n'
done <<<"$files"
if [[ -n $long ]]; then
  printf 'Go files over 500 lines:\n%s' "$long" >&2
  exit 1
fi

scripts/fetch-openapi.sh
go run "$lint" run --allow-parallel-runners
go test ./...
