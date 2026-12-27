# ADR-0006: Restore Copilot CLI configuration per entry

**Date**: 2026-12-27
**Status**: accepted
**Deciders**: CLI maintainers

## Context

Copilot CLI rewrites `providers.json` and `settings.json`, and they hold the user's other providers and settings.

## Decision

The receipt stores only the original `bifrost` provider, its models and the original `model` value.
`unconfigure` changes only those, and keeps a `model` that no longer starts with `bifrost/`.

## Alternatives Considered

### Alternative 1: Restore the whole files, as for most agents
- **Pros**: one restore path.
- **Cons**: undoes later edits by Copilot and the user.
- **Why not**: only Bifrost's entries may be removed.

## Consequences

### Positive
- Later edits survive `unconfigure`.

### Negative
- A second per-entry restore path, beside VS Code's ([ADR-0001](0001-restore-vscode-configuration-per-entry.md)).

### Risks
- A change of the `providers.json` format breaks the ownership rule.
