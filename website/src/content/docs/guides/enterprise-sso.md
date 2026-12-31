---
title: Enterprise SSO
description: Sign in with your browser on Bifrost Enterprise.
---

Use browser SSO for user-scoped inference and to inspect the virtual keys
assigned to your Enterprise identity. The browser reuses the gateway's existing
identity provider session. The CLI receives opaque `ck-bf-agent-*` access and
refresh tokens from Bifrost; it never reads or stores the browser cookie, IdP
access token, or password.

```bash
bifrost context add production --base-url https://gateway.example.com --use
bifrost auth login
bifrost auth whoami --output json
bifrost auth status --output json
bifrost usage
bifrost usage budgets --output json
bifrost usage rate-limits --output yaml
bifrost models list --output table
```

## Assigned virtual keys

When browser SSO is the only configured credential, `virtual-keys list` calls
the user-scoped `/api/agent/virtual-keys` endpoint and returns only keys assigned
to that user. If a management API key or OSS dashboard session is also present,
the same command retains its administrative behavior and calls
`/api/governance/virtual-keys`. Use `virtual-keys assigned` to force the
user-scoped view when both credential types are present.

The gateway resolves your applicable access profile or an assigned virtual key;
the CLI never downloads or stores a virtual-key secret value. To choose among
assigned keys, store only the non-secret row ID:

```bash
bifrost virtual-keys list --output table
bifrost virtual-keys assigned --output table
bifrost auth select-virtual-key "$VIRTUAL_KEY_ID"
bifrost auth clear-selection
```

## Usage and output

`bifrost usage` shows every user-visible budget and rate-limit scope plus top
model and app usage. `summary`, `budgets`, `rate-limits`, `models`, and `apps`
views support table, JSON, YAML, and raw output. Token and request counters
remain integers through decoding and rendering, including values larger than
JavaScript's safe integer range.

Default table output is intentionally compact: list responses fit populated
fields to the terminal width and show at most eight columns, common identity
and status fields come first, and nested values are summarized for terminal
readability. The CLI prints a notice when it omits fields. Use `--output json`
or `--output yaml` for the complete response.

## Requests

SSO inference sends the opaque agent access token as `Authorization: Bearer
...`, identifies itself as the Bifrost CLI, and attributes usage to
`bifrost-cli`. See [credential precedence](/bifrost-cli/guides/contexts/#precedence)
for contexts that also hold a virtual key.

Browser SSO does not authorize administrative management endpoints. Commands
such as `users list`, `providers create`, or `virtual-keys generate` still need
a scoped `bfst-*` [management API key](/bifrost-cli/guides/contexts/).

## Sign-in

For a machine where the browser cannot be launched automatically, keep the CLI
running and open the printed URL yourself:

```bash
bifrost auth login --no-browser
```

The printed URL targets `/api/agent/auth/authorize`. When the browser does not
already have a gateway session, the gateway first shows its normal login page
and preserves the authorization URL in `return_to`; completing login resumes
the CLI flow.

Authentication returns to a `127.0.0.1` callback on the machine running the CLI,
on a free port chosen at sign-in. When the browser runs somewhere else (an SSH
session or a dev container), use either of these:

- **Paste the callback.** After you sign in, the browser is sent to
  `http://127.0.0.1:<port>/callback?code=...&state=...`, which fails to load
  because nothing listens there on the browser's machine. Copy that address from
  the browser and paste it into the waiting `bifrost auth login`, then press
  Enter. The CLI accepts it only if its `state` matches this sign-in. This works
  when `auth login` runs in an interactive terminal; the full-screen launcher
  points you at `bifrost auth login` instead.
- **Forward a fixed port.** Pin the callback port with `--callback-port` or
  `BIFROST_CALLBACK_PORT` and forward it before signing in, for example
  `ssh -L 8765:127.0.0.1:8765 devbox`, then run
  `bifrost auth login --callback-port 8765` on the remote side. The CLI binds
  only to `127.0.0.1` and fails with an error if the port is busy rather than
  picking another one. Forwarding methods that deliver to the container's
  network interface instead of its loopback (such as Docker `-p`) will not reach
  it.

## Token refresh

Access and rotating refresh tokens are stored separately in the operating-system
keyring. An agent-authenticated inference or agent self-service request whose
response identifies a rejected agent session refreshes once and retries once,
including streaming requests. Explicit agent-auth rejections and legacy bare
`401` responses can refresh; unmarked `403` policy failures and virtual-key
policy failures are returned without needlessly rotating a valid session.
Use `bifrost auth logout` to revoke the Enterprise agent session and clear its
local access, refresh, and cached identity values. The implementation uses the
existing `/api/agent/auth/*` contract and requires no gateway schema changes.

The interactive launcher exposes the same flow on its **Enterprise SSO** row.
Select **sign in** to open the PKCE browser flow, or select the signed-in row to
log out and press `y` in the confirmation prompt. After a successful token
exchange, the browser shows a Bifrost CLI completion page, and the launcher
returns to the same context. Saving a new base URL, in the launcher or with
`bifrost config set base-url URL`, revokes and clears the SSO session first. If
the session cannot be cleared, the URL does not change.

CLI browser SSO identifies itself as the public `bifrost-cli` OAuth client.

Failures use the [stable exit codes](/bifrost-cli/reference/cli/#exit-codes).
The open-source CLI depends only on the public Enterprise HTTP wire contract; it
does not import or publish Enterprise implementation code.

## Coding agents

The [compatibility table](/bifrost-cli/guides/coding-agents/#compatibility) says
which agents accept the SSO session. During a session:

<!-- generated:session-refresh -->
- **Claude Code, GitHub Copilot CLI, Pi:** a token helper prints a current token, refreshing it if needed.
- **Codex CLI, Opencode:** the token is fixed for the process; restart after expiry.
<!-- /generated -->

The helper is `bifrost auth print-token --allow-virtual-key`; with GitHub Copilot
CLI and Pi it is not verified on Windows. Claude Code's temporary settings hold no SSO token and
are removed when it exits. Pi keeps the token only in memory.

`bifrost auth print-token --allow-virtual-key` prints the context's virtual key
when there is no SSO session, and an exported `BIFROST_VIRTUAL_KEY` even with a
stored one. Without the flag it prints only the SSO token. A session that can no
longer be refreshed is an error, not a fallback to the key.

Antigravity CLI's Gemini API-key mode sends credentials as `x-goog-api-key`,
while Enterprise agent sessions authenticate through `Authorization: Bearer`. Do
not place an agent token in `GEMINI_API_KEY`; without a virtual key, the launch
fails with a clear instruction to set one.

Claude Code's MCP server gets its headers from
`auth print-token --allow-virtual-key --format headers`, which prints them as a
JSON object.

`bifrost auth print-token` reuses the stored token without contacting the gateway.
It refreshes the token in its last 2 minutes and checks it with the gateway every
5 minutes, so it can print a revoked token for up to 5 minutes.

`bifrost auth print-token` intentionally writes a credential to stdout for
agent helpers and scripts. Do not paste its output into logs or configuration
files. Refresh-token rotation is serialized per context so concurrent helper
processes cannot consume the same refresh token.

Use `bifrost auth print-token --browser-login` to run the Enterprise browser
login flow when no agent token is found in the selected context. The new session
is saved just like `bifrost auth login`; login messages go to stderr and only the
validated token goes to stdout. Without the flag, a missing token remains an
error. Existing tokens use the normal validation and refresh flow without
opening a browser.

OSS gateways retain [password login](/bifrost-cli/guides/contexts/).
