#!/usr/bin/env bash
# Downloads the gateway's bundled OpenAPI document, the source of the operation catalog.
# OPENAPI_REF selects another maximhq/bifrost commit, tag or branch.
set -euo pipefail
cd "$(dirname "$0")/.."

# A commit of upstream dev. Bump it together with catalog.gen.go.
ref=${OPENAPI_REF:-ecd9f5937f3feecf172e51129e20d29ee8665ab3}
out=internal/operations/openapi.json

trap 'rm -f "$out.tmp"' EXIT
curl -fsSL --retry 3 -o "$out.tmp" "https://raw.githubusercontent.com/maximhq/bifrost/$ref/docs/openapi/openapi.json"
mv "$out.tmp" "$out"
