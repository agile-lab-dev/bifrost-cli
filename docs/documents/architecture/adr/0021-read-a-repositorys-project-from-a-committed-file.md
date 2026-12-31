# ADR-0021: Read a repository's project from a committed file

**Date**: 2026-12-31
**Status**: accepted
**Deciders**: CLI maintainers

## Context

The project of a repository had to be typed as a flag at every launch. A gateway session cannot list projects:
`GET /api/governance/projects` returns 401 and there is no user-scoped route.

## Decision

`.bifrost.yaml` at the root of a checkout holds `project-id` or `project-name`, and nothing else. Agent launches, from
the launcher or the command line, read it; a project flag beats it. `configure` ignores it and names the flag to pass.
`chat`, `infer` and `request` ignore it. The launcher takes a typed ID or name, checked with `/v1/models`, until it
closes.

## Alternatives Considered

### Alternative 1: `configure` writes the file's project
- **Pros**: one rule for every way to use an agent.
- **Cons**: `configure` writes user-wide files, such as `~/.claude/settings.json`.
- **Why not**: one repository's project would follow the user into every other one.

### Alternative 2: Save the project in `state.json`
- **Pros**: nothing is committed to the repository.
- **Cons**: every user sets it once per checkout.
- **Why not**: the project belongs to the repository.

## Consequences

### Positive
- A team sets the project once.

### Negative
- Cloning a repository chooses who is charged. The launcher shows the source, and a direct launch prints it.
- The picker cannot list projects until the gateway has a user-scoped route.

### Risks
- A committed file is untrusted input. It takes no URL, credential or command, so it cannot redirect a token.
