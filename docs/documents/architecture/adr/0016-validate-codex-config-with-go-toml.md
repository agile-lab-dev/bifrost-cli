# ADR-0016: Validate Codex config with go-toml, write it with the line editor

**Date**: 2026-12-30
**Status**: accepted
**Deciders**: CLI maintainers

## Context

Bifrost edits the user's `config.toml` in place. Its line editor does not parse TOML, so a case it misreads can
delete or move content and still report success.

## Decision

The line editor keeps writing the file. `github.com/pelletier/go-toml/v2` only validates: the input, and the result
before it is written. An invalid input or result changes nothing.

## Alternatives Considered

### Alternative 1: Decode and encode with a TOML library
- **Pros**: no hand-written scanner.
- **Cons**: the round trip loses comments, order and formatting.
- **Why not**: the file belongs to the user.

### Alternative 2: Line editor without validation
- **Pros**: no dependency.
- **Cons**: a misread writes a broken file.
- **Why not**: review found an unclosed string that made it delete the rest of the file.

## Consequences

### Positive
- An edit that would leave invalid TOML is refused.

### Negative
- One more dependency, and a scanner to maintain.
- A config that the editor could repair, such as one with a duplicated `model_provider`, is now refused.

### Risks
- A valid result can still differ from what the user meant. Tests cover the known cases.
- `go-toml` and Codex's parser can disagree. A byte order mark is one such case, set aside before parsing.
