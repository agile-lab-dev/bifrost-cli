# Plan: the launcher passes the MCP server per launch, with a headers helper (#83, #98)

Worktree `.worktrees/fix-claude-mcp-replace`, branch `fix/claude-mcp-replace`, on top of commit 80c8a79.

**Done when:** a launcher start of Claude Code gives it the gateway's MCP server with the current URL and a credential
read at connect time, and Claude Code's files hold no Bifrost credential for it.

## Facts

Verified with Claude Code 2.1.358 on macOS, temporary `HOME` and `CLAUDE_CONFIG_DIR`, local fake gateway:

- A `--mcp-config` server with `headersHelper` runs the helper and sends its headers, also in an untrusted folder (`-p`).
- It replaces a local or user server of the same name for that run. The saved entry stays.
- `--mcp-config=<value>` followed by a prompt or `mcp list` does not swallow it.
- A local-scope `headersHelper` does not run until the folder is trusted.
- `mcp get` does not print `headersHelper`. It prints `OAuth:` and `Timeout:`.
- `env.MCP_TIMEOUT` in `settings.json` beats the process environment. `--settings` with `MCP_TIMEOUT=1` wins.

From the [MCP docs](https://code.claude.com/docs/en/mcp) and [managed MCP](https://code.claude.com/docs/en/managed-mcp):

- The helper prints a JSON object, has 10 s, runs on each connection and again on 401 or 403.
- With `managed-mcp.json`, Claude Code **exits at startup** when given `--mcp-config`.
- `headersHelper` exists since 1.0.119; its retry on 401 since 2.1.193, without OAuth fallback since 2.1.248.

From `maximhq/bifrost` at 74ee83a (read only):

- `/mcp` takes `Bearer sk-bf-…` virtual keys, and any user that an earlier auth layer identified.
- The Enterprise v2.4.0 changelog says calls from "Bifrost CLI sessions" reach MCP clients.

**Not verified:** that `/mcp` accepts an SSO agent token (Enterprise auth is closed source); Windows and Linux;
interactive mode; whether `mcp remove` clears OAuth tokens.

## Choice

| | Per launch (`--mcp-config`) | Saved entry with `headersHelper` (#83 as written) |
|---|---|---|
| Stored by Claude Code | nothing | command, URL, context |
| Trust dialog | not needed | needed |
| Recognise our entry | only to remove old keys | every launch, by reading `.claude.json` |
| Worktrees | independent | share one entry |
| `claude` started directly | no Bifrost server | has it, needs `bifrost` |

**Recommended: per launch.** The same choice as credentials and `--settings`.

## Design

1. `auth print-token --format headers` prints `{"Authorization":"Bearer <token or key>"}`, plus `x-bf-agent-vk-id` for
   an SSO session with a selected key.
2. A launcher start of Claude writes `mcp.json` beside the temporary `--settings` file and passes `--mcp-config=<path>`:
   server `bifrost`, type `http`, `<base>/mcp`, and `headersHelper` when there is a credential. Direct `bifrost claude`
   is unchanged.
3. With a `managed-mcp.json` on the machine, pass no `--mcp-config` and say so.
4. Old keys: `claude mcp get bifrost`; remove the local entry only when it is `http`, its URL path ends in `/mcp`, its
   only header is `Authorization`, and it has no `OAuth` or `Timeout` line. Nothing is added again.
5. `get` runs with a temporary `--settings` file that sets `MCP_TIMEOUT=1`, and with `cmd.WaitDelay`.

6. Added on approval: `configure claude` saves a user-scope `bifrost` server with the same `headersHelper`, recorded in
   the receipt; `unconfigure claude` removes it. A user-scope server that Bifrost did not save is never touched. It is
   recognised by its exact fields in `.claude.json`. Verified first: a user-scope helper needs no folder trust, and local
   scope outranks it.

## Acceptance criteria

1. Given a virtual key, when the launcher starts Claude, then the MCP file has the URL and helper, and no key is in it,
   in the arguments or in the output.
2. Given an SSO session, then `print-token --format headers` prints the agent token and the selected key ID.
3. Given no credential, then the server has no `headersHelper`.
4. Given a changed key or gateway URL, then the next launch uses it.
5. Given an old local entry that stores a key, then it is removed once.
6. Given a local entry with OAuth, a timeout, another header, path or type, or no header, then it is kept.
7. Given `managed-mcp.json`, then Claude starts without `--mcp-config`.
8. Given a direct `bifrost claude`, then no MCP flag is added.
9. With a non-empty key, no keep, warning or failure output contains it.
10. Given no user-scope `bifrost`, or one Bifrost saved, then `configure claude` saves the current one with no key.
11. Given a user's own user-scope `bifrost`, then `configure` and `unconfigure` leave it and say so.
12. Given an unchanged saved server, then `unconfigure claude` removes it.

## Tasks

1. Tests, then `--format headers` in `internal/command/auth.go`; golden files and generated reference.
2. Tests, then the MCP file in `internal/runtime` (new `claudemcp.go`, one `LaunchSpec` field).
3. Tests, then reduce `internal/mcp` to the old-key removal and messages; `internal/app/app_launch.go` sets the field.
4. Docs: `coding-agents.md`, `enterprise-sso.md`, `HARNESS_SOURCES.md`, `ARCHITECTURE.md` (flows, invariant),
   `changelog.md`; ADR-0017.
5. Targeted tests, a real `claude` run against a fake gateway, simplify, update PR #98.

## Compatibility and risks

- Breaking: `claude` started directly loses the server once its old entry is removed.
- A user's own `bifrost` server is kept on disk but replaced during launcher sessions.
- If the gateway refuses SSO tokens on `/mcp`, SSO users see a failed server.

## Scope

Claude Code and the launcher only. No project headers on MCP, no cleanup of other projects.
