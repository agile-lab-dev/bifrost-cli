# ADR-0010: Block the launcher until the gateway accepts the caller

**Date**: 2026-12-28
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

The virtual key was optional, so a user with no or a wrong credential could choose an agent and only fail inside it
([issue 63](https://github.com/agile-lab-dev/bifrost-cli/issues/63)). Some gateways need no credential.

## Decision

The launcher lists `/v1/models` with the caller's credential. HTTP 401, 403 or a refused SSO refresh disables choosing and
starting agents. Any other failure only warns. `bifrost run` already refuses on this preflight; `--skip-verify` still skips it.

## Alternatives Considered

### Alternative 1: Require a stored virtual key or SSO session
- **Pros**: no request.
- **Cons**: breaks gateways without authentication and accepts wrong keys.
- **Why not**: only the gateway knows what it requires.

### Alternative 2: Block on any failed check
- **Pros**: nothing starts that cannot be verified.
- **Cons**: a slow or broken listing locks the user out.
- **Why not**: it is not an authentication failure.

## Consequences

### Positive
- The user learns how to authenticate before an agent starts.

### Negative
- Opening the launcher and changing the URL or key send requests, and Start waits up to 5 s for them.
- A changed URL receives the virtual key before it is saved, as the model picker already does.

### Risks
- A gateway that lists models without authentication but refuses inference is not detected.
