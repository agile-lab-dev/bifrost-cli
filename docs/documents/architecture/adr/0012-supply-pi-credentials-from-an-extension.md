# ADR-0012: Supply Pi's credential from an extension

**Date**: 2026-12-29
**Status**: accepted
**Deciders**: CLI maintainers

## Context

Bifrost wrote the SSO token or virtual key into Pi's `auth.json`. A launch could not refresh the token,
and `configure` needed a virtual key, stored in plain text.

## Decision

An embedded Pi extension registers the `bifrost` provider. Its `apiKey.resolve` runs
`bifrost auth print-token --allow-virtual-key` before each model request and keeps the result in memory.
A launch passes the command in `BIFROST_PI_AUTH_COMMAND`; `configure` writes it into the extension.
The extension takes the launch's command only when `PI_CODING_AGENT_DIR` equals `BIFROST_PI_AUTH_DIR`.
The command sets `--context` and `--base-url`, so the environment cannot redirect the credential.
Without any credential, a launch sends a placeholder, for a gateway that needs none.

## Alternatives Considered

### Alternative 1: Pi's `oauth` provider
- **Pros**: built-in refresh.
- **Cons**: Pi saves the access token in `auth.json`, and refreshes when under 5 minutes remain.
- **Why not**: Bifrost must not store a credential in a Pi file, and a virtual key saved this way would be
  long-lived. It also saves no code: it still needs an extension, plus a stored login.

### Alternative 2: `"!command"` in `auth.json` or `models.json`
- **Pros**: no extension.
- **Cons**: Pi caches the output for the process.
- **Why not**: no refresh.

## Consequences

### Positive
- No credential in a Pi file.
- A session outlives its access token.

### Negative
- A configured Pi needs the `bifrost` binary and the keyring or `BIFROST_VIRTUAL_KEY`.
- Pi before 0.81.0 does not work.

### Risks
- A change of Pi's extension API or startup order breaks the provider.
