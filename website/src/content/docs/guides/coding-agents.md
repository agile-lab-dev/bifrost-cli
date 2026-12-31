---
title: Coding agents
description: Launch and configure coding agents through your Bifrost gateway.
---

## Agents

<!-- generated:agents -->
| Agent | Commands |
|---|---|
| Claude Code | `claude` |
| Codex CLI | `codex` |
| GitHub Copilot CLI | `copilot` |
| Opencode | `opencode` |
| Pi | `pi` |
<!-- /generated -->

## Compatibility

A one-off launch is `bifrost <agent>`, `bifrost run <agent>` or the launcher. The
two commands are the same: Bifrost reads `--model`, `--project-id`,
`--project-name`, `--worktree`, `--worktree-base` and `--skip-verify` right after
the agent name, and passes it everything from the first other argument. Put global
flags such as `--context` before the agent name. The launcher's `--config` and
`--no-resume` flags are refused before the agent name and passed to the agent
after it.

A launch also takes its project from [`.bifrost.yaml`](/bifrost-cli/guides/projects/#project-file).
SSO is a signed-in [Enterprise session](/bifrost-cli/guides/enterprise-sso/).

<!-- generated:agent-compatibility -->
| Agent | One-off + SSO | One-off + virtual key | `configure` + SSO | `configure` + virtual key |
|---|---|---|---|---|
| Claude Code | Yes | Yes | Yes | Yes |
| Codex CLI | Yes | Yes | Yes | Yes |
| GitHub Copilot CLI | Yes | Yes | Yes | Yes |
| Opencode | Yes | Yes | Yes | Yes |
| Pi | Yes | Yes | Yes | Yes |
| VS Code (Copilot Chat) | — | — | Yes, then paste a virtual key in VS Code | Yes |
<!-- /generated -->

[Credential precedence](/bifrost-cli/guides/contexts/#precedence) says which
credential a launch uses. An OpenCode launch with no model set anywhere
(`--model`, `BIFROST_MODEL` or the context default) keeps the
connection saved by `configure opencode`.

## Launch and configure

```bash
bifrost run claude --model anthropic/claude-sonnet-5 --verbose
bifrost run codex --model openai/gpt-5

# The agent's own arguments need no --
bifrost claude --resume
bifrost codex exec "summarize this repository" --json
```

Start an agent in a git worktree with `--worktree`:

```bash
bifrost run codex --worktree feature/x --worktree-base main
bifrost codex --worktree feature/x
```

An agent alias takes the same Bifrost flags. To pass `--worktree` to the agent
itself, put it after `--`: `bifrost codex -- --worktree x`. See
[Worktrees](/bifrost-cli/guides/worktrees/).

Claude Code launches and `configure claude` set `ENABLE_TOOL_SEARCH=true` and
`CLAUDE_CODE_ENABLE_GATEWAY_MODEL_DISCOVERY=1`, unless you set them.

Launcher sessions use temporary configuration where required. Persistent native
configuration is explicit and reversible:

```bash
bifrost configure claude --model anthropic/claude-sonnet-5
bifrost unconfigure claude
```

`configure` and `unconfigure` take any agent in [Agents](#agents). OpenCode, Pi
and Copilot CLI need a model the first time they are configured, from `--model`
or a default.

<!-- generated:agent-files -->
| Agent | Files written by `configure` | Moved by |
|---|---|---|
| Claude Code | `~/.claude/settings.json`, `~/.claude.json` (MCP server) | `CLAUDE_CONFIG_DIR` (`.claude.json` only) |
| Codex CLI | `~/.codex/config.toml` | `CODEX_HOME` |
| GitHub Copilot CLI | `~/.copilot/providers.json`, `~/.copilot/settings.json` | `COPILOT_HOME`, `COPILOT_PROVIDERS_CONFIG` |
| Opencode | `~/.config/opencode/opencode.json` | `OPENCODE_CONFIG`, `XDG_CONFIG_HOME` |
| Pi | `~/.pi/agent/models.json`, `~/.pi/agent/settings.json`, `~/.pi/agent/extensions/bifrost-auth.ts` | `PI_CODING_AGENT_DIR` |
| VS Code (Copilot Chat) | `Code/User/chatLanguageModels.json` in the user configuration directory | `XDG_CONFIG_HOME` (Linux) |
<!-- /generated -->

An existing `opencode.jsonc` is written instead of `opencode.json`.

`configure claude` and `bifrost claude` store no credential. Claude Code runs
`bifrost auth print-token --allow-virtual-key` as its `apiKeyHelper`: it prints
the SSO token, otherwise the virtual key, and an exported `BIFROST_VIRTUAL_KEY`
before a stored session. So a configured Claude Code needs that
`bifrost` binary, and an unlocked keyring or `BIFROST_VIRTUAL_KEY`. Rerun
`configure claude` after moving the binary. It does not work with a custom
`BIFROST_STATE_PATH`. `configure claude` sets `ANTHROPIC_AUTH_TOKEN` and
`ANTHROPIC_API_KEY` to empty in `settings.json`, so a key exported in your shell
does not replace the helper's. It refuses a `--base-url` other than the selected
context's URL. Rerun `configure claude` after you change that URL: until then
Claude Code calls the old gateway with the context's current credential.

Claude Code's bare mode ignores the helper in your settings. Start it with one of:

```bash
claude --bare --settings ~/.claude/settings.json
bifrost claude -- --bare
```

Claude Code gets the gateway's MCP server, `bifrost` at `/mcp`, with a
`headersHelper` that runs `bifrost auth print-token --format headers` at each
connection. So Claude Code saves no key, and an SSO session works if your gateway
accepts it on `/mcp`.

- Every one-off launch passes the server for that session, through
  `--mcp-config`. It replaces a `bifrost` server of your own for the session and
  leaves what you saved.
- `configure claude` adds it as a user-scope server, for `claude` started directly;
  `unconfigure claude` removes it, from the `CLAUDE_CONFIG_DIR` that `configure`
  used. A user-scope `bifrost` server that you added or changed is kept. There is
  one such server: after `unconfigure` in one context, rerun `configure claude` in
  another that needs it.
- With a `managed-mcp.json`, your organization controls the MCP servers and Bifrost
  adds none.

For other agents every launch prints the `/mcp` URL: the launcher on stdout, a
direct launch on stderr unless you pass `--quiet` before the agent name.

An earlier version saved your key in a local `bifrost` server of each project. The
next launch of Claude Code there removes it, only if it is exactly
what was saved: an HTTP server at `/mcp` whose one header is `Bearer sk-bf-…`,
with no other setting. It keeps anything else. In other projects, and for a key of
another form, run `claude mcp remove -s local bifrost`. A saved server without a
key stays, and outranks the user-scope one.

A Claude Code configured by an earlier version keeps its key in `settings.json`
until you rerun `configure claude` or `unconfigure claude`.

`configure pi` stores no credential, with SSO or a virtual key. It adds the
extension `extensions/bifrost-auth.ts`, which runs
`bifrost auth print-token --allow-virtual-key` before each model request. So a
configured Pi needs that `bifrost` binary, and an unlocked keyring or
`BIFROST_VIRTUAL_KEY`. Rerun `configure pi` after moving the binary. A configured Pi
has no credential when you start it with extensions disabled. `configure pi` refuses a `--base-url` other
than the selected context's URL.

A Pi configured by an earlier version keeps its key in `auth.json` until you
rerun `configure pi`, which removes it.

A `bifrost claude` launch overrides the gateway, credential and models that
`configure` saved, through a temporary `--settings` file that carries over the
rest of your `settings.json` and of your own `--settings`. Keys that the project's
`.claude/settings.json` or `settings.local.json` set are left out of the copy of
your `settings.json`, so the project's value applies.

`configure codex` and `bifrost codex` store no credential, with SSO or a virtual
key. Codex runs `bifrost auth print-token --allow-virtual-key` as the `auth`
command of the `bifrost` provider, keeps the token for 5 minutes, and runs the
command again when the gateway rejects it.

- It needs Codex 0.118.0 or later. An earlier version sends no credential.
- `bifrost codex` removes `OPENAI_API_KEY` from Codex's environment, even one you
  exported, so scripts run in the session do not get it.
- It needs that `bifrost` binary, and an unlocked keyring or
  `BIFROST_VIRTUAL_KEY`. Rerun `configure codex` after moving the binary. It does
  not work with a custom `BIFROST_STATE_PATH`.
- `configure codex` refuses a `--base-url` other than the selected context's URL,
  and keeps your `auth.json`.
- When the command fails, Codex sends the request without a credential. A gateway
  that accepts anonymous requests answers it, without attribution. A gateway that
  refuses it makes Codex show the command's error.
- Codex also asks the gateway for its own model catalog, and logs
  `ERROR ... failed to refresh available models` because the gateway's list has
  another format. Requests still work.
- The Codex app and IDE extension do not see variables exported in your shell, and
  may prompt for the keyring. This is not tested.
- A Codex configured by an earlier version keeps its key in `config.toml` until you
  rerun `configure codex` or `unconfigure codex`. Add `--force` if the file
  changed since `configure`, for example because Codex edited it: your changes are
  kept.

`configure` never saves Enterprise SSO tokens.

A Codex launch uses a temporary `CODEX_HOME` started from your `config.toml`, so
MCP servers, project trust entries and preferences remain available, while
authentication files and session history stay isolated. Changes made inside it
are discarded when Codex exits.

Both `configure codex` and `bifrost codex` change nothing and report an error when
your `config.toml` is not valid TOML, or when the edit would make it invalid, for
example because `model_providers.bifrost` is declared as dotted keys or an inline
table. Fix the file and run the command again.

Pi needs version 0.81.0 or later. It preserves other providers, and declares every Bifrost model as able to think;
`/thinking` picks the level. Launches with `bifrost pi` can use the saved model
without `--model`. Temporary launch configuration is removed on exit while
sessions and existing resources remain available. The
[model lists](/bifrost-cli/guides/models-and-pricing/#model-lists) say which
models an agent can switch between.

`configure copilot` and [`configure vscode`](/bifrost-cli/guides/vscode/) rewrite
only the Bifrost entry of their files: other providers are preserved, comments are
lost, and one context at a time can configure each. They declare every model to
accept images and tools, so images fail on text-only models.

## OpenCode

Bifrost needs OpenCode 2.6.0 or later. `configure opencode`, `bifrost opencode`
and the launcher's **Start** refuse an older one; `unconfigure opencode` works
with any version. The launcher installs OpenCode 2 with
`npm install -g --allow-scripts=@opencode/cli @opencode/cli`. The flag lets npm
run the script that sets up the binary; npm 11 warns about it. Remove 1.x first,
or the install fails:

```bash
npm uninstall -g opencode-ai
```

`configure opencode` and `bifrost opencode` store no credential, with SSO or a
virtual key. OpenCode runs
`bifrost auth print-token --allow-virtual-key --format=json` as the `bifrost`
identity, and sends the token in the provider's `Authorization` header.

- It needs that `bifrost` binary, and an unlocked keyring or
  `BIFROST_VIRTUAL_KEY`. Rerun `configure opencode` after moving the binary. It
  does not work with a custom `BIFROST_STATE_PATH`.
- OpenCode keeps a token for 5 minutes, or until 30 s before its expiry. It does
  not run the command again when the gateway rejects the token. Restart the
  `bifrost opencode` session, or run `opencode service stop` if you started
  `opencode` directly.
- The background service of a directly started `opencode` does not see a
  `BIFROST_VIRTUAL_KEY` that you export after it started. Use the keyring.
- When the command fails, the request fails and OpenCode shows only the exit
  status. Run `bifrost auth status`.
- `bifrost opencode` removes `OPENAI_API_KEY` from OpenCode's environment, even
  one you exported.
- A launch with a model passes a temporary config in `OPENCODE_CONFIG`, deleted on
  exit, and starts OpenCode with `--standalone`: its shared server ignores
  `OPENCODE_CONFIG`.
- `configure opencode` refuses a `--base-url` other than the selected context's
  URL, and removes a `providers.bifrost` entry, which would replace the Bifrost
  provider.
- An OpenCode configured by an earlier version keeps its key in `opencode.json`
  until you rerun `configure opencode` or `unconfigure opencode`.

## GitHub Copilot CLI

`bifrost copilot` and `configure copilot` add a `bifrost` provider to Copilot's
`providers.json`; no GitHub login is needed. A first launch needs a model, so that
Copilot cannot fall back to a GitHub model.

- A launch passes a temporary copy of `providers.json` in
  `COPILOT_PROVIDERS_CONFIG`. Sessions, MCP servers and settings stay available.
  Inherited `COPILOT_PROVIDER_*` variables are dropped, and `COPILOT_MODEL` is
  set to the gateway model.
- `/model` offers the reasoning effort levels the gateway reports for each model,
  or `none`, `low`, `medium`, `high`, `xhigh` and `max` when it reports
  none. Without a model list, the added model has no levels.
- Headers of the `bifrost` provider, including the project, are kept only while
  its gateway URL stays the same.
- No credential is written. Copilot runs
  `bifrost auth print-token --allow-virtual-key` as its `apiKeyCommand` before
  each model request: it prints the SSO token, otherwise the virtual key.
- So Copilot needs that `bifrost` binary, and an unlocked keyring or
  `BIFROST_VIRTUAL_KEY`. Rerun `configure copilot` after moving the binary.
- `configure` sets `model` to `bifrost/<id>` in `settings.json`. It refuses a
  `--base-url` other than the selected context's URL.
- When the command fails, Copilot shows only
  `COPILOT_PROVIDER_API_KEY_COMMAND exited with status 1`. Run
  `bifrost auth status`.
- A Copilot configured by an earlier version keeps its key in `providers.json`
  until you rerun `configure copilot` or `unconfigure copilot`.
- `unconfigure` restores only the `bifrost` provider, its models and `model`; a
  `model` you moved to another provider is kept.

Upstream configuration contracts and tested versions are recorded in
[HARNESS_SOURCES.md](https://github.com/agile-lab-dev/bifrost-cli/blob/main/HARNESS_SOURCES.md).

Restoration receipts are owner-readable only. `unconfigure` refuses to overwrite
an agent file edited after Bifrost configured it unless `--force` is supplied.

Codex's `/model` picker is backed by Codex's own catalog, not Bifrost's
`/v1/models` response. The launcher can pass an arbitrary provider-qualified
model at process startup, but an in-session `/model provider/model` attempt may
leave the previous Codex model selected. Use `/status` to verify it and relaunch
with `bifrost run codex --model provider/model` when necessary.

## Claude Code models per role

<!-- generated:claude-roles -->
Each context can assign models to Claude Code roles: `opus`, `sonnet`, `haiku`, `fable`, `subagent`, `auto_mode`, `web_search`.
Unset `opus`, `sonnet`, `haiku`, `fable` use the main model.
<!-- /generated -->

```bash
bifrost context set-model haiku anthropic/claude-haiku-4-5
bifrost context unset-model haiku
bifrost context models [name-or-id]
```

The [launcher](/bifrost-cli/start/launcher/#ready-screen-keys) edits them too.

`set-model` and `unset-model` change the current context. `--model` changes only
the main model. A main model that is a Claude Code alias such as `opus` is not
copied to unset roles; `opusplan` needs real `opus` and `sonnet` models. Other
unset roles are left alone. Roles apply to launches and to `configure claude`.
A launch overrides the roles it sets, but a role that `configure claude` saved and
the launch does not set stays in effect, so rerun `configure claude` after
clearing a role or switching contexts.
