# ADR-0003: Distribute through unsigned GitHub Releases

**Date**: 2026-12-25
**Status**: accepted
**Deciders**: CLI maintainers

## Context

Self-update read the upstream download host, so a release could be replaced by the upstream binary.
There were no releases. Users are developers on macOS, Windows and Linux.

## Decision

A hand-pushed `vX.Y.Z` tag publishes raw binaries, `checksums.txt` and install scripts to GitHub Releases.
Self-update and the scripts read only those. Binaries are not signed.

## Alternatives Considered

### Alternative 1: Archives
- **Pros**: smaller downloads.
- **Cons**: self-update needs extraction code.
- **Why not**: raw binaries are enough.

### Alternative 2: Homebrew, winget, Scoop
- **Pros**: familiar install and upgrade commands.
- **Cons**: more channels to maintain.
- **Why not**: one script per OS covers developers.

### Alternative 3: Signed native installers
- **Pros**: no OS warnings.
- **Cons**: paid certificates and high effort.
- **Why not**: users are developers who run a script.

### Alternative 4: release-please
- **Pros**: automatic versions.
- **Cons**: needs a changelog change.
- **Why not**: tagging by hand is enough.

## Consequences

### Positive
- One tag releases everything, with no signing cost or extra credential.

### Negative
- Gatekeeper and SmartScreen can block browser downloads.

### Risks
- Checksums ship with the binaries, so they detect corruption, not a compromised release.
  Only the workflow is meant to publish.
