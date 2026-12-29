# ADR-0013: Supply Copilot's credential from a command

**Date**: 2026-12-29
**Status**: accepted
**Deciders**: CLI maintainers

## Context

`configure copilot` and virtual-key launches wrote the key into `providers.json` as `apiKey`, and
`configure` needed a virtual key.

## Decision

Bifrost writes `apiKeyCommand`, never `apiKey`:
`bifrost --context=<id> --base-url=<url> auth print-token --allow-virtual-key`, rendered for the system shell.
`configure` and every launch with a credential use it. `--context` and `--base-url` keep the environment from
redirecting the credential.

## Alternatives Considered

### Alternative 1: `apiKeyCommand` without flags for SSO launches only
- **Pros**: smaller change.
- **Cons**: two commands, and it depends on inherited variables.
- **Why not**: virtual-key launches and `configure` would still store the key.

### Alternative 2: `COPILOT_PROVIDER_*` variables
- **Pros**: no file.
- **Cons**: one model only.
- **Why not**: `configure` cannot set them.

## Consequences

### Positive
- No credential in a Copilot file that Bifrost writes.
- `configure copilot` works with SSO.

### Negative
- A configured Copilot needs the `bifrost` binary and the keyring or `BIFROST_VIRTUAL_KEY`.
- Copilot hides why the command failed.

### Risks
- Another Copilot version treats `apiKeyCommand` differently.
