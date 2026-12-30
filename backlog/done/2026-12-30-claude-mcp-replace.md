# Plan: the launcher updates its Claude MCP entry (#53)

Superseded by [the per-launch plan](2026-12-30-claude-mcp-per-launch.md).

Worktree `.worktrees/fix-claude-mcp-replace`, branch `fix/claude-mcp-replace`.

**Cause:** `AttachBestEffort` (`internal/mcp/mcp.go`) only runs `claude mcp add`/`add-json bifrost`. Claude Code 2.1.358
exits 1 when the name exists in local scope, so the first URL and key stay, and each later launch warns.

**Done when:** a launch after a key or gateway URL change leaves the new values in the local `bifrost` entry, and an
entry the user configured differently is untouched.

## Observed with Claude Code 2.1.358 (temporary `HOME` and `CLAUDE_CONFIG_DIR`)

- A second add exits 1: `MCP server bifrost already exists in local config`.
- The local entry is keyed by the main repository root: all worktrees and subdirectories share it. Outside git it is
  keyed by the exact directory. Claude computes this, so Bifrost does not have to.
- `claude mcp get bifrost` prints the local entry first, with `Scope`, `Type`, `URL` and header names (values
  `[REDACTED]`). It does not print `headersHelper`.
- `get` connects to the server: 30 s on an unreachable URL, 0.3 s with `MCP_TIMEOUT=1`.
- `claude mcp remove -s local bifrost` leaves user and project scope entries in place.

## Design

On a failed add:

1. Run `MCP_TIMEOUT=1 claude mcp get bifrost` in the launch directory.
2. The entry is Bifrost's when all hold: local scope, type `http`, URL path ends in `/mcp`, and no header other than
   `Authorization`.
3. Bifrost's: `claude mcp remove -s local bifrost`, then add again.
4. Another local entry: keep it and print `MCP: keeping your own 'bifrost' server.`
5. No local entry, or `get` or `remove` fails: today's warning.

A successful first add runs no extra command. Values are not compared: `get` redacts the key, so an owned entry is
rewritten on each launch.

## Acceptance criteria

1. Given no local `bifrost` entry, when the launcher attaches, then it runs one add and nothing else.
2. Given an owned entry with an old key or URL, then it is removed from local scope and added with the current values.
3. Given an owned entry with a key and no current virtual key, then the new entry has no `Authorization` header.
4. Given a local `bifrost` that is stdio or SSE, has another URL path, or has another header, then nothing is removed
   and the launcher says it keeps it.
5. Given an add that fails and no local entry shown, or a failing `get` or `remove`, then nothing more is changed and
   the warning appears.
6. Given a failing second add, then the warning shows the manual command.
7. All commands run in the launch directory, and no output contains the virtual key.

## Tasks

1. Tests first (`internal/mcp/mcp_test.go`), AC 1-7, with an injected command runner that records argv and directory and
   returns canned `get` output. No fake binary, so the tests run on Windows too.
2. `internal/mcp/mcp.go`: unexported runner behind `AttachBestEffort` (signature unchanged), ownership check, replace.
3. Docs: the launcher MCP paragraph in `website/src/content/docs/guides/coding-agents.md`; the `get`/`remove` contract
   and tested version in `HARNESS_SOURCES.md`.
4. Add a `[fix]:` line to `changelog.md`.
5. Verify: `GOWORK=off go test ./internal/mcp ./internal/app`, then a real `claude` run in a temporary config. CI runs
   the gates.
6. Move this plan to `backlog/done/`; open the PR.

## Compatibility and risks (to confirm)

- An owned-looking entry written by hand (for example another gateway's `/mcp` under the name `bifrost`) is replaced.
- A hand-added `headersHelper` or OAuth setting on such an entry is lost, because `get` does not show it.
- `get` output is not a documented format. If it changes, nothing is removed and the warning appears.
- Two sessions in one repository with different contexts share the entry: the last launch wins.
- Old keys remain in projects not launched again, and possibly in Claude's `backups/` folder.
- #83 will have to extend the ownership check to the entry it writes.

## Scope

No `headersHelper` (#83), no change to other scopes or agents, no cleanup of other projects. No ADR.
