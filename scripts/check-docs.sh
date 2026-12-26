#!/usr/bin/env bash
# Builds the documentation site; the build fails on a broken internal link.
set -euo pipefail
cd "$(dirname "$0")/../website"

npm ci
npm run build
