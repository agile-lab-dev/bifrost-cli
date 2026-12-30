# ADR-0007: Configure Claude Code with a token helper

**Date**: 2026-12-27
**Status**: accepted, extended to virtual keys by [ADR-0014](0014-supply-claude-code-credentials-from-a-helper.md)
**Deciders**: CLI maintainers

## Context

`configure` stored a virtual key, so SSO-only users could not configure Claude Code.
Claude Code 2.1.358 ranks its saved `settings.json` above the process environment, and a saved `apiKeyHelper`
also runs during launches that bring their own credential.

## Decision

With a stored SSO session for the context's saved URL, `configure claude` stores
`bifrost --context <id> auth print-token` as `apiKeyHelper` and no key.
Every Claude launch passes a temporary `--settings` file: the user's settings, then their `--settings`,
then the launch's gateway, credential, helper (or an empty one) and models.
Keys that the project's `.claude/settings.json` or `settings.local.json` set are left out of the user's copy, so
the project's value applies.

## Alternatives Considered

### Alternative 1: Keep `configure` virtual-key only
- **Pros**: no saved helper to override.
- **Cons**: SSO-only users cannot configure Claude Code.
- **Why not**: Claude Code supports a helper, so no token needs to be stored.

### Alternative 2: Only silence the saved helper in launches
- **Pros**: smaller change.
- **Cons**: a saved gateway URL and key still beat the launch.
- **Why not**: a launch could send its credential to another context's gateway.

## Consequences

### Positive
- No credential in `settings.json` for SSO users.
- A launch uses the context it was started with.

### Negative
- A temporary file holds the virtual key while Claude runs.
- A saved helper breaks when the binary moves, the session ends or `BIFROST_STATE_PATH` is custom.

### Risks
- A change of Claude Code's settings precedence breaks the override.
