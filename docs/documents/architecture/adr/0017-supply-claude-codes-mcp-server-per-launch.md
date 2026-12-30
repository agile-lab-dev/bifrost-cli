# ADR-0017: Supply Claude Code's MCP server with a headers helper, per launch

**Date**: 2026-12-30
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

The launcher saved the gateway's MCP server with `claude mcp add-json`: the virtual key ended up in Claude Code's files,
a saved entry was never updated, and an SSO session was not passed
([issue 83](https://github.com/agile-lab-dev/bifrost-cli/issues/83)).

## Decision

The server's headers come from `auth print-token --allow-virtual-key --format headers`, set as `headersHelper`. Every
one-off launch, from the launcher or the command line, passes the server in a temporary `--mcp-config` file and saves
nothing. `configure claude` saves it in
user scope with `claude mcp add-json`, records it in the receipt, and `unconfigure` removes it while unchanged.

## Alternatives Considered

### Alternative 1: A saved local-scope entry per project
- **Pros**: `claude` started directly has it after one launcher start.
- **Cons**: needs folder trust, is shared by worktrees, and `claude mcp get` does not show the helper.
- **Why not**: Bifrost could not tell its entry from the user's.

### Alternative 2: Only per launch
- **Pros**: nothing saved anywhere.
- **Cons**: a configured Claude Code has no MCP server.
- **Why not**: `configure` is for using Claude Code without the launcher.

## Consequences

### Positive
- No credential in Claude Code's files. A new key or URL applies on the next launch.
- This replaces the consequence of [ADR-0014](0014-supply-claude-code-credentials-from-a-helper.md) that the launcher
  passes the key to `claude mcp add-json`.

### Negative
- `claude` started directly has no server unless `configure claude` added it.
- A launcher session overrides a user's own `bifrost` server.
- Removing keys saved earlier reads `.claude.json` and repeats how Claude Code keys a project. A server in any other
  form stays.

### Risks
- A change of Claude Code's scope precedence or helper behaviour leaves the server unauthenticated.
