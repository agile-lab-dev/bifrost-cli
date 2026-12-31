# Coding-agent integration sources

Configuration contracts checked October 28, 2026. These references support the
CLI implementation; they do not change the gateway's API or documentation.

## Pi

Tested with `@earendil-works/pi-coding-agent` 1.12.0 (`pi`). Needs 0.81.0 or
later, which can register a complete provider.

- Upstream: https://github.com/earendil-works/pi
- Models: https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/models.md
- Settings: https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/settings.md
- Authentication: https://github.com/earendil-works/pi/blob/main/packages/coding-agent/docs/providers.md

Use `PI_CODING_AGENT_DIR` or `~/.pi/agent`. Register Bifrost's OpenAI-compatible
endpoint as `providers.bifrost` in `models.json`, set `defaultProvider` and
`defaultModel` in `settings.json`. No file holds a credential: the extension
`bifrost-auth.ts` registers a complete `bifrost` provider whose `apiKey.resolve`
runs `bifrost auth print-token` before each model request, ignoring saved auth.
`models.json` sets the placeholder `apiKey: bifrost-extension`; without it some
starts failed with "No models available". A copy in `extensions/` wins over one
loaded with `-e`, so a launch passes its command in `BIFROST_PI_AUTH_COMMAND`.
A launch also lists the extension in the temporary `settings.json`, for child
processes.
The model API is `openai-completions`; `authHeader: true` sends a bearer key.
The temporary launch directory retains access to native sessions and resources.

## Codex CLI

Checked December 31, 2026, against `codex-cli` 0.169.0 and a local fake gateway:

- Configuration reference: https://learn.chatgpt.com/docs/config-file/config-reference
- Source, tag `rust-v0.169.0`: `codex-rs/login/src/auth/external_bearer.rs` and
  `codex-rs/model-provider-info/src/lib.rs` in https://github.com/openai/codex
- `model_providers.<id>.auth` holds `command` (argv, no shell), `args` and `timeout_ms` (default 5000). The trimmed
  stdout is the bearer token. The command inherits the environment.
- `auth` cannot be combined with `env_key`, `experimental_bearer_token` or `requires_openai_auth = true`.
- The token is cached for `refresh_interval_ms` (default 300000). The command runs again after a 401.
- A failed command leaves the request without `Authorization`.
- With `auth`, Codex also calls `GET <base_url>/models?client_version=...`, and logs an error for the OpenAI list format.
- `auth` first appears in 0.118.0. Earlier versions were not run.

## GitHub Copilot CLI

Tested with Copilot CLI 1.0.129 (macOS). Checked December 27, 2026, against a local
fake gateway, including a tool call. A real gateway, a session with a GitHub login
and Windows are not verified.

- BYOK: https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/use-byok-models
- Local help: `copilot help providers-local`, `copilot help providers-env`

`providers.json` (in `COPILOT_HOME`, default `~/.copilot`, or the file named by
`COPILOT_PROVIDERS_CONFIG`) holds `providers[]` and `models[]`. Bifrost owns the
provider named `bifrost` (`type: openai`, base URL `/openai/v1`, `apiKey` or
`apiKeyCommand`, `headers`) and the models with `provider: bifrost` (`id`,
`maxPromptTokens`, `maxOutputTokens`, `capabilities.supports`). Bifrost writes only
`apiKeyCommand`. A model is selected
as `bifrost/<id>`, by `--model` or `model` in `settings.json`. A file named by
`COPILOT_PROVIDERS_CONFIG` beats `COPILOT_PROVIDER_*` variables. `COPILOT_MODEL`
beats `model` in `settings.json`, and `--model` beats both.

`capabilities.supports.reasoning_effort` lists the levels the model picker offers.
Checked December 30, 2026 against a fake gateway: the picked level is sent. No
level was sent until one was picked, also with a saved `effortLevel`.

`apiKeyCommand`, checked December 29, 2026, with `-p` runs on the same version:

- It runs before every model request, and its output is sent as
  `Authorization: Bearer`, as `apiKey` is.
- After a 401, Copilot runs it again and retries.
- It inherits Copilot's environment.
- An 8 s command works. With a 35 s one, no request reached the gateway.
- On failure Copilot prints only `COPILOT_PROVIDER_API_KEY_COMMAND exited with status 1`.

## VS Code (Copilot Chat)

Tested with VS Code 1.151.1. Checked December 24, 2026. A chat or agent-mode
request against the generated file is not yet verified.

- Model providers: https://code.visualstudio.com/docs/agent-customization/model-providers
- Bifrost guide: https://docs.getbifrost.ai/cli-agents/github-copilot

`Code/User/chatLanguageModels.json` is a JSONC array of providers, identified by
`vendor` and `name`. Bifrost owns the `customendpoint` provider named `Bifrost`,
with `apiType: chat-completions` and the full `/openai/v1/chat/completions` URL on
each model. A model needs `id`, `name`, `url`, `toolCalling`, `vision`,
`maxInputTokens` and `maxOutputTokens`. `supportsReasoningEffort` lists the
levels the model picker offers; VS Code 1.151.1 reads it and sends
`reasoning_effort`, `medium` by default (`high` for Claude models). Checked
December 30, 2026 in the installed bundle, not run live.

`apiKey` is a `${input:chat.lm.secret.<id>}` reference to VS Code's secret storage.
VS Code does not prompt for a reference that has no secret: requests fail with
`authentication is required`. The user sets the key with **Update API Key**, which
replaces the reference, deletes the old secret and rewrites the file with a new key
order. Per-model choices live under the provider's `settings`. VS Code watches the
file, so no reload is needed.

Checked December 30, 2026 in the installed bundle: a custom endpoint has no
credential command, and no `code` flag or `vscode://` link that opens **Update API
Key** or model management was found.

## Pi thinking

Checked December 29, 2026, Pi 1.12.0: `providers.bifrost.models[].reasoning: true`
enables thinking levels. Without it, thinking is off.

## Model lists and limits

Checked December 26, 2026.

- Pi 1.11.0: `providers.bifrost.models[]` takes `contextWindow` and `maxTokens`,
  each optional.
- OpenCode: `provider.bifrost.models.<id>.limit` requires both `context` and
  `output`. https://opencode.ai/config.json

## Model prices

Checked December 26, 2026. The gateway's `/v1/models` gives `pricing` in USD per
token; every client below takes USD per million tokens.

- Pi 1.11.0: `providers.bifrost.models[].cost` needs `input`, `output`,
  `cacheRead` and `cacheWrite`. A partial `cost` makes Pi reject all of `models.json`.
- OpenCode: `provider.bifrost.models.<id>.cost` takes `input`, `output`,
  `cache_read` and `cache_write`. OpenCode 2 converts this format on load.
- Claude Code 2.1.358: managed settings `modelPricing.overrides`, keyed by model
  ID. A row needs `input`, `output`, `cacheRead`, `cacheWrite5m` and
  `cacheWrite1h`; versions before 2.1.334 need `cacheWrite`.
  https://code.claude.com/docs/en/settings-reference#modelpricing

## OpenCode 2 credentials and install

Checked December 31, 2026. Source [`anomalyco/opencode`](https://github.com/anomalyco/opencode) `v2.7.0` and
OpenCode 2.7.0 (macOS) against a local fake gateway. Windows, a real SSO gateway and a 2.6.0 binary are not tested.

- `identities.<name>` with `type: "command"` runs an argv that inherits the server's environment, with a 60 s limit.
  Stdout is a bare token or JSON `{"token", "expires_at"}`. It is cached 5 minutes, or until 30 s before
  `expires_at`, and not rerun on 401. A failed command stops the request, showing the exit status but not stderr.
- `identities` first appear in 2.6.0 (source only).
- The `{identity:<name>}` placeholder works in `provider.<id>.options.headers`, and the header wins over `apiKey`.
  `providers.<id>.identity` does not work with a `provider` block, and a `providers.<id>` entry replaces that block.
- `OPENCODE_CONFIG` is merged over the global file, also with `--standalone`.
- The npm package is `@opencode/cli`. Its binary is set up by a `postinstall` script, which npm 12 blocks unless
  `--allow-scripts=@opencode/cli` is given. A global `opencode-ai` makes its install fail with `EEXIST`.

## Claude Code MCP servers

Tested with Claude Code 2.1.358 (macOS), against a local fake gateway. Checked December 30, 2026. Windows is not
verified. [MCP docs](https://code.claude.com/docs/en/mcp), [managed MCP](https://code.claude.com/docs/en/managed-mcp).

- A `--mcp-config` server replaces a saved one of the same name for that run. Its `headersHelper` needs no folder
  trust. With `managed-mcp.json`, Claude Code exits when given the flag.
- A user-scope `headersHelper` needs no folder trust either; a local-scope one does. Local scope outranks user scope.
- `mcp add-json -s user` exits 1 when the name exists there. It writes `mcpServers` in `.claude.json`, under
  `CLAUDE_CONFIG_DIR` or the home directory.
- A local server is keyed in `.claude.json` by the main checkout for a linked worktree, by the checkout for a
  submodule or a separate git directory, and by the directory outside git. A linked worktree of the last two is
  keyed by the common git directory.

## Claude Code settings precedence

Tested with Claude Code 2.1.358 (macOS). Checked December 27, 2026, against a local
fake gateway. Windows is not verified.

- `env` in `~/.claude/settings.json` beats the process environment.
- `ANTHROPIC_AUTH_TOKEN` beats `apiKeyHelper` for `Authorization`, but the helper
  still runs and its output is sent as `x-api-key`.
- `--settings` beats `settings.json`, and an empty `env` value or `apiKeyHelper`
  switches off the saved one. A hook in both files runs once.
- `--settings` must precede a subcommand. Given twice, the last one wins.
- Checked December 30, 2026: an `apiKeyHelper` output is sent as `Authorization: Bearer` and `x-api-key`. A shell
  `ANTHROPIC_AUTH_TOKEN` replaces the first and `ANTHROPIC_API_KEY` the second, unless `env` in `settings.json` sets
  that variable to empty.

## Regression checks

`internal/harness/additionalagents_test.go` covers native file merging,
credential precedence and temporary launch cleanup.
`scripts/testconfigure.py` runs the built Bifrost executable for configure,
unconfigure and argument forwarding. Its opt-in native test executes the installed
Pi CLI against a local streaming HTTP fixture and checks model routing and
credentials without reaching a paid inference endpoint.

## Project attribution contracts

Checked November 6, 2026:

- Claude Code custom headers: https://code.claude.com/docs/en/llm-gateway-connect#send-additional-headers
- Claude Desktop `inferenceCustomHeaders` and helper arguments: https://claude.com/docs/third-party/claude-desktop/configuration
- Desktop helper JSON and refresh lifecycle: https://claude.com/docs/third-party/claude-desktop/credential-helper
- Codex provider `http_headers`: https://developers.openai.com/codex/config-reference
- OpenCode provider `options.headers`: https://opencode.ai/docs/providers#custom-provider
- Pi provider headers: https://github.com/earendil-works/pi/tree/main/packages/coding-agent/docs

These are client configuration contracts, not proof of live Desktop acceptance.
Desktop helper output is cached and supplies no documented Claude Project identifier;
a static project selection must not be advertised as per-conversation switching.
