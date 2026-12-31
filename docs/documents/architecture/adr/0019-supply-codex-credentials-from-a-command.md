# ADR-0019: Supply Codex's credential from a command

**Date**: 2026-12-31
**Status**: accepted
**Deciders**: CLI maintainers

## Context

`configure codex` wrote the virtual key into `config.toml` as `experimental_bearer_token`, and needed a virtual
key. A launch passed the key or SSO token in `OPENAI_API_KEY`, fixed for the process.

## Decision

Bifrost writes `[model_providers.bifrost.auth]` with `command` and `args` for
`bifrost --context=<id> --base-url=<url> auth print-token --allow-virtual-key`, and no `env_key` or bearer token.
`configure` and every launch with a credential use it. `--context` and `--base-url` keep the environment from
redirecting the credential. There is no plain-text opt-out.

## Alternatives Considered

### Alternative 1: `env_key` only
- **Pros**: no command.
- **Cons**: the credential exists only where the variable is set.
- **Why not**: `codex` started directly has no credential.

### Alternative 2: A shell script as `command`
- **Pros**: one string to write.
- **Cons**: an extra file.
- **Why not**: Codex takes argv.

### Alternative 3: The command for `configure` only
- **Pros**: launches keep working with older Codex and log no extra error.
- **Cons**: two paths, and a launch's SSO token is not refreshed.
- **Why not**: Claude Code, Copilot and Pi use a command for both.

## Consequences

### Positive
- No credential in a Codex file that Bifrost writes.
- `configure codex` works with SSO, and a session outlives its token.

### Negative
- Codex 0.118.0 or later, the `bifrost` binary and the keyring or `BIFROST_VIRTUAL_KEY` are needed at run time.
- Codex logs `failed to refresh available models` and makes extra requests.

### Risks
- When the command fails, an open gateway accepts the anonymous request.
