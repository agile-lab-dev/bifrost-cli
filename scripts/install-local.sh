#!/usr/bin/env bash
# Builds this checkout and installs it over the release in ~/.bifrost/bin (macOS and Linux).
# Run install.sh to go back to the latest release.
set -euo pipefail
cd "$(dirname "$0")/.."

scripts/build.sh

dir=$HOME/.bifrost/bin
(umask 077 && mkdir -p "$dir")
# Like install.sh: a rename replaces the old binary in one step, even while it runs.
stage=$(mktemp "$dir/.bifrost-stage.XXXXXX")
trap 'rm -f "$stage"' EXIT
cp bin/bifrost "$stage"
chmod 755 "$stage"
mv -f "$stage" "$dir/bifrost"

echo "Installed $dir/bifrost: $("$dir/bifrost" version)"
found=$(command -v bifrost || true)
[[ $found == "$dir/bifrost" ]] || echo "warning: 'bifrost' on PATH is ${found:-missing}, not this install" >&2
