---
title: Coding agents
description: Launch and configure Claude Code, Codex, OpenCode, Gemini CLI, Pi, Antigravity and GitHub Copilot CLI.
---

## Agents

<!-- generated:agents -->
| Agent | Commands |
|---|---|
| Antigravity CLI | `antigravity`, `agui`, `agy`, `anti-gravity` |
| Claude Code | `claude` |
| Codex CLI | `codex` |
| GitHub Copilot CLI | `copilot` |
| Gemini CLI | `gemini` |
| Opencode | `opencode` |
| Pi | `pi` |
<!-- /generated -->

## Launch and configure

```bash
bifrost run claude --model anthropic/claude-sonnet-5 -- --verbose
bifrost run codex --model openai/gpt-5

# Direct aliases forward native arguments without requiring --
bifrost claude --resume
bifrost codex exec "summarize this repository" --json
```

Launcher sessions use temporary configuration where required. Persistent native
configuration is explicit and reversible:

```bash
bifrost configure claude --model anthropic/claude-sonnet-5
bifrost unconfigure claude
bifrost configure codex --model openai/gpt-5
bifrost unconfigure codex
bifrost configure opencode --model openai/gpt-5
bifrost unconfigure opencode
bifrost configure gemini --model gemini/gemini-2.5-pro
bifrost unconfigure gemini
bifrost configure pi --model openai/gpt-5
bifrost unconfigure pi
bifrost configure anti-gravity --model gemini/gemini-2.5-pro
bifrost unconfigure anti-gravity
bifrost configure copilot --model openai/gpt-5
bifrost unconfigure copilot
```

All agents support persistent configuration with a virtual key. Codex embeds
the key in its custom provider in `config.toml` and preserves `auth.json`; it honors
`CODEX_HOME`. OpenCode honors `XDG_CONFIG_HOME` and `OPENCODE_CONFIG`, and needs
a model on first configuration. Gemini uses `settings.json` and `.gemini/.env`;
a project `.env` can override the user configuration. Short-lived Enterprise SSO
tokens are never persisted by `configure`.

Pi writes `models.json`, `settings.json`, and `auth.json` in `~/.pi/agent`
(or `PI_CODING_AGENT_DIR`). It requires a model on first configuration and preserves
other providers. Launch with `bifrost pi`; subsequent launches can use the saved
model without `--model`. Temporary launch configuration is removed on exit while
sessions and existing resources remain available.

Pi, OpenCode and Copilot CLI list every chat model of the gateway: see
[model lists](/bifrost-cli/guides/models-and-pricing/#model-lists).

## GitHub Copilot CLI

`bifrost copilot` and `configure copilot` add a `bifrost` provider to Copilot's
`providers.json`; no GitHub login is needed. A first run needs `--model`, so that
Copilot cannot fall back to a GitHub model.

- A launch passes a temporary copy of `providers.json` in
  `COPILOT_PROVIDERS_CONFIG`. Sessions, MCP servers and settings stay available.
  Inherited `COPILOT_PROVIDER_*` variables are dropped, and `COPILOT_MODEL` is
  set to the gateway model.
- Headers of the `bifrost` provider, including the project, are kept only while
  its gateway URL stays the same.
- With Enterprise SSO, the provider runs `bifrost auth print-token` before each
  request. This is not verified on Windows.
- `configure` stores the virtual key in `providers.json` (owner-only) and sets
  `model` to `bifrost/<id>` in `settings.json`. Comments in these files are lost.
  It honors `COPILOT_HOME` and `COPILOT_PROVIDERS_CONFIG`.
- `unconfigure` restores only the `bifrost` provider, its models and `model`; a
  `model` you moved to another provider is kept.
- One context at a time can configure Copilot CLI.
- Every model is declared to accept images and tool calls. Images fail on
  text-only models.

## Antigravity

Antigravity CLI uses the `agy` executable. Install it using Google's official
instructions before launching. Its command names are equivalent, including for
configure/unconfigure.
Its native `~/.gemini/antigravity-cli/settings.json` selects the Gemini API provider
and custom model. Persistent configuration also adds a managed `agy` function to
Bash's `.bashrc` or Zsh's `.zshrc` (honoring `ZDOTDIR`) because the native CLI reads
the key and endpoint from `GEMINI_API_KEY` and `GOOGLE_GEMINI_BASE_URL`. Start a new
shell to use that function. These variables are scoped to `agy`. Other shells can
launch through Bifrost, which injects them directly. Temporary launches lock and
restore the native startup settings, retaining unrelated changes saved by agy.
A forced kill can leave a `.bifrost-lock` file; inspect the settings and remove the
lock before retrying. Antigravity may make background helper requests using its
own default model, so the virtual key must permit those models as needed.

Upstream configuration contracts and tested versions are recorded in
[HARNESS_SOURCES.md](https://github.com/agile-lab-dev/bifrost-cli/blob/main/HARNESS_SOURCES.md).

Restoration receipts are owner-readable only. `unconfigure` refuses to overwrite
an agent file edited after Bifrost configured it unless `--force` is supplied.

Codex's `/model` picker is backed by Codex's own catalog, not Bifrost's
`/v1/models` response. The launcher can pass an arbitrary provider-qualified
model at process startup, but an in-session `/model provider/model` attempt may
leave the previous Codex model selected. Use `/status` to verify it and relaunch
with `bifrost run codex --model provider/model` when necessary.

OpenCode renders its own conversation UI. Both `bifrost launch` and the direct
`bifrost opencode` alias give the harness native terminal passthrough. When
`~/.config/opencode/tui.json` has no theme, the launcher supplies OpenCode's
`system` theme; set an explicit theme in that file if the ANSI palette has low
contrast. OpenCode 2.x does not accept `--model` on its TUI command, and its
shared background server ignores `OPENCODE_CONFIG`. Thus, for OpenCode 2.x, the
launcher starts OpenCode with `--standalone` and sets the model in the
generated config.

## Claude Code models per role

Each context can assign models to Claude Code roles: `opus`, `sonnet`, `haiku`,
`fable`, `subagent`, `auto_mode`, and `web_search`.

```bash
bifrost context set-model haiku anthropic/claude-haiku-4-5
bifrost context unset-model haiku
bifrost context models [name-or-id]
```

In the chooser, press `c` with Claude Code selected to view, set, and clear them.

`set-model` and `unset-model` change the current context. Unset `opus`, `sonnet`,
`haiku`, and `fable` use the main model (`--model` changes only that), unless it
is a Claude Code alias such as `opus`; `opusplan` needs real `opus` and `sonnet`
models. Other unset roles are left alone. Roles apply to launches and to
`configure claude`. Once configured, the `env` block in Claude's `settings.json`
overrides launches, so rerun `configure claude` after changing roles or
switching contexts; until then launches use the old values.
