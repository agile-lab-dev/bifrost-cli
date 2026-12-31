---
title: Projects (Enterprise)
description: Attribute usage to a project.
---

Use `--project-id ID` or `--project-name NAME` on `chat`, `infer`, `request`, harness launches, the launcher, and supported `configure` commands. The flags are mutually exclusive and keep user authentication separate from cost attribution.

```sh
bifrost claude --project-name customer-alpha
bifrost infer responses --project-id PROJECT_ID --file request.json --stream
bifrost configure claude --project-name customer-alpha
bifrost auth print-token --format claude-desktop --project-id PROJECT_ID
```

## Project file

Commit a `.bifrost.yaml` at the root of a repository to give its agent launches a project. Set one of the two keys:

```yaml
project-name: customer-alpha
# or
project-id: 7f3c2a10-customer
```

`bifrost <agent>`, `bifrost run <agent>` and the [launcher](/bifrost-cli/start/launcher/#projects) read it from the root
of the checkout where Bifrost starts, also when the agent starts in another worktree. A direct launch prints
`Project customer-alpha from .bifrost.yaml` on stderr. The first of these wins:

1. A choice in the launcher, `none` included
2. `--project-id` or `--project-name`
3. `.bifrost.yaml`

Both keys, an empty value or invalid YAML is an error. An unknown key is a warning. The file holds a project only, so a
cloned repository cannot redirect your token.

`chat`, `infer` and `request` ignore the file. `configure` ignores it too, because it writes user-wide settings: it
prints the flag to pass. A project that `configure` saved still applies when you choose `none` in the launcher.

A project from the file has the limits of the flags: OpenCode needs `--model`, and Claude Code's own `--settings` is
refused.

## Agents

<!-- generated:agent-projects -->
| Agent | Project selection |
|---|---|
| Claude Code | Yes |
| Codex CLI | Yes |
| GitHub Copilot CLI | Yes |
| Opencode | Yes |
| Pi | Yes |
<!-- /generated -->

Unsupported combinations return an error. Native arguments belong after `--`; managed native settings can override generated settings. Desktop helper JSON contains a token and must not be logged or committed.
