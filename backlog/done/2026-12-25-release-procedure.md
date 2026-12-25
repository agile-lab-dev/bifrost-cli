# Release procedure from git tags

Issue: [#6](https://github.com/agile-lab-dev/bifrost-cli/issues/6)

## Goal

Pushing a `vX.Y.Z` tag publishes a GitHub Release that macOS, Windows and Linux users install with
one command. Self-update reads that release, not the upstream download host.

## Current state

- `scripts/build.sh` takes the version from the `version` file (`1.0.0`). There are no tags or releases.
- `internal/update` reads `https://downloads.getmaxim.ai`, so a released build could replace itself
  with the upstream binary.
- CI exists (`ci.yml`, [ADR-0002](../docs/documents/architecture/adr/0002-enforce-quality-gates-in-ci.md)),
  unlike what the issue says. The release workflow reuses it.
- All darwin and windows targets cross-compile with `CGO_ENABLED=0`; `check-full.sh` already lints Linux.
- The repository is public, so downloads need no credential.

## Approach

**Release assets** (raw binaries, no archives):
`bifrost_<os>_<arch>[.exe]` for `darwin`, `linux`, `windows` on `amd64` and `arm64`,
`checksums.txt` (`sha256sum` format), `install.sh`, `install.ps1`, `LICENSE`.

**Latest version**: request `https://github.com/agile-lab-dev/bifrost-cli/releases/latest` without
following the redirect and read the tag from `Location`. This avoids the API rate limit (60/h per IP)
and skips pre-releases. Downloads use `releases/download/<tag>/<asset>`.

**Release build**: version matches `vX.Y.Z` or `vX.Y.Z-<pre-release>`, without a `git describe`
suffix (`-<n>-g<hash>`) or `-dirty`. Only release builds check for and install updates.

**Install scripts**: install into `~/.bifrost/bin`, which self-update already manages.
They print how to add it to `PATH` and edit no profile. `BIFROST_VERSION` pins a tag;
`BIFROST_DOWNLOAD_URL` replaces the releases base URL (tests and mirrors).

Rejected:

- Archives: self-update would need extraction code.
- release-please: tags are pushed by hand.
- Signing, Homebrew, winget, native installers: out of scope in the issue.

## Impact

| Component | Impact | Files |
|---|---|---|
| `update` | GitHub Releases source, `checksums.txt`, release-build rule | `internal/update/` |
| CLI contract | **`bifrost update` fails on a non-release build** (today: "Already up to date") | `internal/update/` |
| Version source | **`version` file removed** | `version`, `scripts/build.sh` |
| Release | New GoReleaser config and workflow; `ci.yml` gains `workflow_call` | `.goreleaser.yaml`, `.github/workflows/` |
| Install | New scripts and their tests | `scripts/install.sh`, `scripts/install.ps1`, `scripts/testinstall.py` |
| Docs | Install, release steps, ADR-0003 | `README.md`, `docs/`, `changelog.md`, `agent-instructions/VERSION_CONTROL.md` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| A cached upstream version in `state.json` is offered forever, because a cache hit renews its timestamp | Med | Med | A cache hit keeps the original timestamp (AC-4) |
| Binaries are unsigned; a browser download is blocked by Gatekeeper or SmartScreen | Med | Med | Document the script install as the supported path |
| Checksums come from the same release as the binaries, so they detect corruption, not a compromised release | Low | High | Record in ADR-0003; only the workflow publishes |
| A published release is broken | Low | High | Smoke job installs it on three OSes; delete the release by hand |
| Builds made before this change still update from upstream | High | Low | Reinstall with the script; note in changelog |

Dependencies: the first real run needs the workflow merged to `main` and permission to push tags.

## Acceptance criteria

### AC-1: Self-update installs from GitHub Releases
**Given** a release build `v1.0.0` and latest release `v1.1.0`
**When** `bifrost update` runs
**Then** it downloads `bifrost_<os>_<arch>[.exe]`, verifies it against `checksums.txt` and replaces
the binary, keeping its permissions. It sends no request to `downloads.getmaxim.ai`.

### AC-2: Failures leave the binary untouched
**Given** a missing latest release, a missing asset, a missing `checksums.txt`, no entry for the asset
or a wrong hash
**When** `bifrost update` runs
**Then** it fails with an error naming the cause, and the binary is unchanged.

### AC-3: Non-release builds do not update
**Given** version `dev`, `v1.0.0-3-gabc1234` or `v1.0.0-dirty`
**When** `bifrost update` or the launcher's background check runs
**Then** no request is sent. `update` exits 1 with "not a release build"; the launcher offers nothing.

### AC-4: Stale cached version expires
**Given** a cached latest version checked 23 hours ago
**When** the check reads the cache
**Then** the stored timestamp is unchanged, and after 24 hours the check fetches again.

### AC-5: Version comes from the tag
**Given** a commit tagged `v1.2.3` and a clean tree
**When** `scripts/build.sh` runs
**Then** `bifrost version` reports `v1.2.3`. Without any tag it reports `dev`. No `version` file exists.

### AC-6: Install scripts
**Given** a local release server
**When** `install.sh` (macOS, Linux) or `install.ps1` (Windows) runs
**Then** the binary for the OS and architecture is in `~/.bifrost/bin`, `bifrost version` reports the
tag, the `PATH` instruction is printed and no profile changes.

### AC-7: Install scripts refuse bad input
**Given** a wrong or missing checksum, or an unsupported OS or architecture
**When** an install script runs
**Then** it exits non-zero and installs nothing; an existing binary is unchanged.

### AC-8: A tag publishes a release
**Given** tag `v1.0.0-rc.1` pushed
**When** the release workflow finishes
**Then** CI passed first, the release is marked pre-release with every asset listed above, and smoke
jobs on macOS, Windows and Linux installed it and got `v1.0.0-rc.1` from `bifrost version`.
A CI failure publishes nothing.

## Tasks

- [x] T1: derive the version from `git describe --tags --match 'v*' --dirty`, else `dev`; delete `version`. AC-5
- [x] T2: release-build rule and cache timestamp fix in `internal/update`, tests first. AC-3, AC-4
- [x] T3: GitHub Releases source and `checksums.txt` parsing (depends on T2). AC-1, AC-2
- [x] T4: `install.sh`, `install.ps1` and `testinstall.py`, run by `check-full.sh` and the macOS and Windows CI jobs. AC-6, AC-7
- [x] T5: `.goreleaser.yaml` and `release.yml` (pinned actions, `contents: write` on the publish job only, smoke jobs) (depends on T1, T3, T4). AC-8
- [x] T6: README, `docs/ARCHITECTURE.md`, `changelog.md`, bump rules, ADR-0003 (distribution through unsigned GitHub Releases).
- [ ] T7: after merge, push `v1.0.0-rc.1` and check AC-8. Needs your go-ahead at that time.

## Assumptions

- The first stable release is `v1.0.0`.
- Release notes are generated by GitHub.

## Out of scope

Signing and notarization, Homebrew, winget, Scoop, native installers, release-please, tag protection rules.
