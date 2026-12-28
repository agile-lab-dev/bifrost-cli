# ADR-0008: Remove tab mode

**Date**: 2026-12-28
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

`--tabs` ran harnesses inside a terminal multiplexer built into the CLI. Native passthrough was the default.
The multiplexer parsed and redrew harness output with its own stream code and `github.com/maximhq/vt10x`.
It did not survive some malformed escape sequences and lost a character split across two reads,
so the weekly fuzz run was documented as failing. On Windows, `--tabs` ran one session at a time, without a multiplexer.

## Decision

Remove tab mode: the flag, its code, the `vt10x` dependency and its fuzz targets. `--tabs` fails as an unknown flag.
Native passthrough is the only mode.

## Alternatives Considered

### Alternative 1: Keep tabs and fix the escape sequence bugs
- **Pros**: users keep several sessions in one window.
- **Cons**: the CLI keeps maintaining a terminal emulation layer and `vt10x`.
- **Why not**: native passthrough, the default, needs none of it.

### Alternative 2: Keep `--tabs` as an ignored no-op
- **Pros**: scripts and aliases that pass it keep working.
- **Cons**: a flag that does nothing, and no sign that tabs are gone.
- **Why not**: backward compatibility is not required.

## Consequences

### Positive
- Much less code and one dependency fewer.
- The fuzz targets that failed are gone.
- Chooser messages, which native mode dropped, are now shown.

### Negative
- Breaking change: commands that pass `--tabs` fail.
- No built-in way to switch between sessions.

### Risks
- Users who relied on tabs need a terminal multiplexer or several terminal windows.
