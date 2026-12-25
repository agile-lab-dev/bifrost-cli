#!/bin/sh
# Installs the Bifrost CLI from GitHub Releases into ~/.bifrost/bin (macOS and Linux).
#   BIFROST_VERSION       tag to install; default: the latest release
#   BIFROST_DOWNLOAD_URL  releases base URL, for mirrors and tests
set -eu

fail() {
  echo "bifrost install: $*" >&2
  exit 1
}

download() {
  curl -fsSL -o "$2" "$1" || fail "cannot download $1"
}

# main runs only once the whole script has arrived, so a cut-off pipe does nothing.
main() {
  case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "unsupported operating system $(uname -s)" ;;
  esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) fail "unsupported architecture $(uname -m)" ;;
  esac
  asset=bifrost_${os}_$arch

  releases=${BIFROST_DOWNLOAD_URL:-https://github.com/agile-lab-dev/bifrost-cli/releases}
  if [ -n "${BIFROST_VERSION:-}" ]; then
    url=$releases/download/$BIFROST_VERSION
  else
    url=$releases/latest/download
  fi

  tmp=$(mktemp -d)
  stage=
  trap 'rm -rf "$tmp" "$stage"' EXIT
  download "$url/$asset" "$tmp/$asset"
  download "$url/checksums.txt" "$tmp/checksums.txt"

  expected=$(awk -v name="$asset" '$2 == name { print $1 }' "$tmp/checksums.txt")
  [ -n "$expected" ] || fail "no checksum for $asset"
  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$tmp/$asset")
  else
    actual=$(shasum -a 256 "$tmp/$asset")
  fi
  [ "${actual%% *}" = "$expected" ] || fail "checksum mismatch for $asset"

  dir=$HOME/.bifrost/bin
  # Bifrost keeps its configuration in ~/.bifrost, private to the user.
  (umask 077 && mkdir -p "$dir")
  # Copy next to the target first: a rename there replaces the old binary in one step.
  stage=$(mktemp "$dir/.bifrost-stage.XXXXXX")
  cp "$tmp/$asset" "$stage"
  chmod 755 "$stage"
  mv -f "$stage" "$dir/bifrost"

  echo "Installed $dir/bifrost"
  case :$PATH: in
    *:"$dir":*) ;;
    *)
      echo "Add it to PATH by putting this line in your shell profile:"
      echo "  export PATH=\"$dir:\$PATH\""
      ;;
  esac
}

main
