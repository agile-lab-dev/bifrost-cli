# ADR-0020: Supply OpenCode's credential from a command

**Date**: 2026-12-31
**Status**: accepted
**Deciders**: CLI maintainers

## Context

`configure opencode` wrote the virtual key into `opencode.json` as `options.apiKey`, and needed a virtual key. A
launch wrote the key or SSO token into a temporary file, fixed for the process. OpenCode 2.6.0 added command
identities.

## Decision

Bifrost writes `identities.bifrost` with the command
`bifrost --context=<id> --base-url=<url> auth print-token --allow-virtual-key --format=json`, and the header
`Authorization: Bearer {identity:bifrost}` on the `bifrost` provider. `configure` and every launch that writes a
config use it; without a credential a launch writes `dummy-key`. Bifrost supports OpenCode 2.6.0 or later, installs
`@opencode/cli`, and removes nothing: an older OpenCode is refused with the commands to replace it. An unreadable
version is accepted. There is no plain-text opt-out.

## Alternatives Considered

### Alternative 1: `{env:}` or `{file:}` placeholders
- **Pros**: work with OpenCode 1.x.
- **Cons**: the value is fixed for the process, or kept in a plain-text file.
- **Why not**: a directly started OpenCode has no credential, or a secret stays on disk.

### Alternative 2: A plugin with a `command` sign-in method
- **Pros**: part of `/connect`.
- **Cons**: stores the output once in OpenCode's database.
- **Why not**: it never reruns the command.

### Alternative 3: A plain-text key for OpenCode older than 2.6.0
- **Pros**: 1.x users keep working.
- **Cons**: two paths, and keys on disk.
- **Why not**: the maintainers accepted the breaking change.

## Consequences

### Positive
- No credential in an OpenCode file that Bifrost writes.
- `configure opencode` works with SSO, and a session outlives its token.

### Negative
- Users of 1.x must replace it.
- The `bifrost` binary and the keyring or `BIFROST_VIRTUAL_KEY` are needed at run time.

### Risks
- OpenCode caches the token and does not rerun the command on 401, so a revoked token stays until it expires.
