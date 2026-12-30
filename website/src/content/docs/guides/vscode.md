---
title: VS Code (Copilot Chat)
description: Add gateway models to VS Code Copilot Chat.
---

`configure vscode` adds the gateway's chat models to VS Code as one provider named
`Bifrost`. It is not a coding agent and has no launcher entry.

```bash
bifrost configure vscode                  # every chat model
bifrost configure vscode --model openai/gpt-5 --model anthropic/claude-sonnet-5
bifrost unconfigure vscode
```

On first setup, give VS Code a virtual key. VS Code does not ask for it, so do
this from the Command Palette:

<!-- generated:vscode-key-steps -->
1. Run **Chat: Manage Language Models**.
2. Open the Bifrost provider menu.
3. Choose **Update API Key**.
4. Paste a virtual key.
<!-- /generated -->

The CLI lists models with your SSO session or virtual key and never writes either
to the VS Code file. When it asks you to set the key:

- With a virtual key, in an interactive terminal, it copies the key to the
  clipboard and brings VS Code to the front, so you only run the steps and paste.
  `--no-clipboard` skips the copy, and `--no-browser` leaves VS Code alone.
  Clipboard managers and Apple's Universal Clipboard can keep or sync the copied key.
  On Linux the copy needs `wl-clipboard`, `xclip` or `xsel`.
- Without one, it prints the gateway's virtual keys page. On first setup it opens
  that page too; `--no-browser` only prints it.

- The list holds the models that report both `max_input_tokens` and
  `max_output_tokens`, and a chat method if they report `supported_methods`.
  Without `--model`, the CLI prints the IDs it skips. Rerun the command when the
  gateway's models change.
- The list shows what the CLI's credential can see, which can differ from what the
  key you paste into VS Code allows.
- Agent mode fails on a model without tool support.
- The model picker offers the reasoning effort levels the gateway reports for the
  model, or `none`, `minimal`, `low`, `medium`, `high`, `xhigh` and `max` when it
  reports none. VS Code sends `medium` by default (`high` for Claude models), also
  for a model without reasoning, whose provider may reject it. Choose another
  level in the picker.
- A rerun keeps the provider's `apiKey` and `settings` and regenerates the rest.
  It refuses an entry edited by hand unless `--force` is supplied.
- `unconfigure` restores only the `Bifrost` entry, keeping its current `apiKey` and
  `settings`, or removes it if there was none. VS Code can keep the stored key.
- VS Code sends the stored key to whatever URL the models point at. When that
  gateway changes, on `configure` or `unconfigure`, the CLI warns you to set the
  key again.
- [Shared rules](/bifrost-cli/guides/coding-agents/#launch-and-configure) with Copilot
  CLI cover other providers, comments, contexts and images.

The [file](/bifrost-cli/guides/coding-agents/#launch-and-configure) is in
`~/Library/Application Support` on macOS, `$XDG_CONFIG_HOME` or `~/.config` on Linux and `%AppData%` on Windows.
VS Code Insiders and non-default profiles are not covered.
Copilot Business and Enterprise administrators must allow **Bring Your Own
Language Model Key in VS Code**.
