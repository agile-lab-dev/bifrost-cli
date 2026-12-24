# ADR-0001: Restore VS Code configuration per entry

**Date**: 2026-12-24
**Status**: accepted
**Deciders**: CLI maintainers

## Context

`chatLanguageModels.json` is shared with other providers, and VS Code edits it.

## Decision

The receipt stores only the original `Bifrost` entry, or that there was none.
`unconfigure` changes only that entry and keeps the current `apiKey` and `settings`.

## Alternatives Considered

### Alternative 1: Restore the whole file, as for other agents
- **Pros**: one restore path for every agent.
- **Cons**: undoes later changes to other providers.
- **Why not**: VS Code and the user keep editing the file after `configure`.

## Consequences

### Positive
- Later changes to other providers survive `unconfigure`.

### Negative
- `unconfigure` needs its own comparison and restore logic for VS Code.

### Risks
- A key stored by VS Code can remain after the entry is removed.
