# ADR-0018: Resolve launcher and direct launches by one precedence

**Date**: 2026-12-30
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

The launcher resolved the gateway, model and credentials on its own and ignored flags and `BIFROST_*` variables. The
model was stored three times, one of them for all contexts, so one gateway's model could reach another
([issue 105](https://github.com/agile-lab-dev/bifrost-cli/issues/105)).

## Decision

A choice made in the launcher, then a flag, then the environment, then the context, then unset. Flags and variables are
never saved. Within one source, SSO beats the virtual key if the agent accepts it, so an exported virtual key beats a
stored session. The launcher takes no gateway flag or variable: it edits the context's URL, so a session never goes
to, or is stored from, another gateway. Each context stores one model. `internal/resolve` holds the rules for `command` and `app`.

## Alternatives Considered

### Alternative 1: The four-step model order of issue 105
- **Pros**: keeps the last selection.
- **Cons**: a context default silently overrides the pick at the next launch.
- **Why not**: a pick must survive.

### Alternative 2: `command` resolves once and passes the values to `app`
- **Pros**: no new package.
- **Cons**: the launcher resolves again after each edit, so the rules would exist twice.
- **Why not**: two copies drift.

### Alternative 3: Drop the SSO token when the environment has a key
- **Pros**: no order to carry with the credentials.
- **Cons**: `auth status` and `doctor` need both.
- **Why not**: the session would look absent.

## Consequences

### Positive
- The launcher, `bifrost <agent>` and `bifrost run <agent>` start the same launch from the same context.

### Negative
- A saved launcher model and `default_model` in `config.json` are no longer read.
- A forgotten `BIFROST_VIRTUAL_KEY` moves usage from the user to the key. The Ready screen and `auth status` show it.

### Risks
- An exported key of another gateway goes to the selected one, as it did for direct launches.
