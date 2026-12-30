---
title: Models and pricing
description: How agents list gateway models and report their cost.
---

List the gateway's models with `bifrost models list`.

## Model lists

Pi, OpenCode and Copilot CLI launches and `configure` list every chat model of the gateway, so
you can switch inside the agent; `--model` sets the default. Token limits come from
the gateway (OpenCode needs both the context and the output limit). Rerun
`configure` to refresh the list: it also removes OpenCode's Bifrost models that the
gateway no longer lists, including ones you added (Copilot CLI too). If the list
is unavailable, Bifrost warns, keeps the configured models and adds the selected
one if missing. An OpenCode launch does this only when a model is set (`--model`
or a default).

## Cost stats

So that each agent reports the gateway's prices (`pricing` in `/v1/models`):

- **Pi and OpenCode:** launches and `configure` write each listed model's price.
  Bifrost warns if the selected model has none. Setups configured earlier get
  prices when you rerun `configure`.
- **Claude Code:** it reads prices only from managed settings. Print them, then
  have an administrator add the JSON to the managed settings file:

  ```bash
  bifrost models claude-pricing > modelPricing.json
  ```

  <!-- generated:managed-settings -->
  | OS | Managed settings file |
  |---|---|
  | macOS | `/Library/Application Support/ClaudeCode/managed-settings.json` |
  | Linux, WSL | `/etc/claude-code/managed-settings.json` |
  | Windows | `C:\Program Files\ClaudeCode\managed-settings.json` |
  <!-- /generated -->

  Prices apply to the gateway's full model ID, such as
  `anthropic/claude-sonnet-4-6`. Select models by that ID: a bare
  `claude-sonnet-4-6` keeps Claude Code's list price.

  Check the result with `/cost`. An MDM
  policy can override the file. Run the command again when gateway prices change.
- **Codex, Antigravity, Copilot CLI and VS Code:** no price setting was found.

Cache writes use the gateway's `input_cache_write` price, or the input price without one.
