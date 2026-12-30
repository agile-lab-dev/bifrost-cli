# ADR-0014: Supply Claude Code's credential from a helper

**Date**: 2026-12-30
**Status**: proposed
**Deciders**: CLI maintainers

## Context

With a virtual key, `configure claude` wrote it into `settings.json`, and a launch into the temporary `--settings` file.
[ADR-0007](0007-configure-claude-code-with-a-token-helper.md) used a helper for SSO only.

## Decision

`configure claude` and every launch with a credential set `apiKeyHelper` to
`bifrost --context=<id> --base-url=<url> auth print-token --allow-virtual-key`, rendered for the system shell.
`configure` also sets `ANTHROPIC_AUTH_TOKEN` and `ANTHROPIC_API_KEY` to empty in `env`, because a shell variable
otherwise beats the helper.

## Alternatives Considered

### Alternative 1: Helper for `configure` only
- **Pros**: smaller change.
- **Cons**: launches still write the key to a file, and two commands remain.
- **Why not**: Copilot and Pi launches already write no credential.

### Alternative 2: Require launching through `bifrost`
- **Pros**: nothing saved.
- **Cons**: `claude` started directly would not work.
- **Why not**: Claude Code supports a helper.

## Consequences

### Positive
- No credential in the settings files Bifrost writes for Claude Code.

### Negative
- A configured Claude Code needs the `bifrost` binary and the keyring or `BIFROST_VIRTUAL_KEY`.
- The launcher's MCP attach still passes the virtual key to `claude mcp add-json`.

### Risks
- A change of Claude Code's settings precedence or helper behaviour breaks authentication.
