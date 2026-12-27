---
title: CLI reference
description: Commands, global flags and exit codes.
---

Run `bifrost <command> --help`, or `-h`, for the usage of a command. `version` is the
exception: it prints the version. Where a command takes an ID or path, put `--help`
after it. After a subcommand, agent name, ID or path, help can need a configured
gateway URL. `usage <view>`, `api describe` and `resources describe` report an error
instead.

## Commands

<!-- generated:commands -->
| Command | Purpose |
|---|---|
| `launch` | Open the coding-agent launcher |
| `run` | Run a coding agent directly |
| `<agent>` | Run a [coding agent](/bifrost-cli/guides/coding-agents/#agents) directly |
| `configure` | Persist reversible coding-agent or VS Code configuration |
| `unconfigure` | Restore coding-agent or VS Code configuration from a receipt |
| `context` | Manage gateway contexts |
| `config` | Get or set local context defaults |
| `auth` | Manage context credentials and sessions |
| `usage` | Show user-scoped budgets, rate limits, and usage |
| `status`, `doctor` | Inspect gateway connectivity and authentication |
| `resources` | Discover first-class resource commands |
| `models` | List and inspect models |
| `providers` | Manage providers |
| `credentials` | Manage provider credentials |
| `virtual-keys` | Manage inference virtual keys |
| `keys` | Short alias for virtual-keys |
| `management-keys` | Manage Enterprise administrative API keys |
| `teams`, `customers` | Manage governance entities |
| `users` | Manage Enterprise users |
| `business-units` | Manage Enterprise business units |
| `roles` | Manage Enterprise RBAC roles |
| `model-configs` | Manage governance model configurations |
| `pricing-overrides` | Manage model pricing overrides |
| `prompts`, `skills` | Manage reusable gateway content |
| `plugins`, `webhooks` | Manage gateway extensions |
| `mcp-clients` | Manage MCP gateway connections |
| `virtual-mcps` | Manage virtual MCP servers |
| `alert-rules` | Manage Enterprise alerting |
| `guardrails` | Manage Enterprise guardrails |
| `devices`, `edge` | Manage Enterprise agent fleet policy |
| `logs`, `mcp-logs` | Query observability data |
| `chat` | Create a chat completion |
| `infer` | Invoke a canonical inference endpoint |
| `request` | Call any gateway-relative HTTP endpoint |
| `http request` | Structured alias for request |
| `api` | Discover and call bundled OpenAPI operations |
| `update`, `version` | Update or inspect this CLI |
| `completion` | Generate shell completion |
<!-- /generated -->

## Global flags

<!-- generated:global-flags -->
| Flag | Effect |
|---|---|
| `--context NAME` | Select a named gateway context |
| `--base-url URL` | Override the gateway URL |
| `--output FORMAT` | table, json, yaml, or raw |
| `--timeout DURATION` | Request timeout; header timeout for streams (default 30s) |
| `--debug` | Print request diagnostics |
| `--quiet` | Suppress successful response output |
<!-- /generated -->

## Exit codes

<!-- generated:exit-codes -->
| Code | Meaning |
|---|---|
| `0` | Success |
| `1` | General/usage error |
| `3` | Authentication/authorization |
| `4` | Not found |
| `5` | Conflict |
| `6` | Timeout or gateway/server unavailable |
<!-- /generated -->

"Unavailable" (`6`) covers timeouts, HTTP 5xx, and DNS or connection failures.
`status` and `auth status` exit `0` when a check fails; `doctor` exits `1`.
