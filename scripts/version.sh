#!/usr/bin/env bash
# Prints the version of the checkout in the current directory: the vX.Y.Z tag,
# with a git describe suffix past it, or "dev" without a tag.
set -euo pipefail
git describe --tags --match 'v*' --dirty 2>/dev/null || echo dev
