---
title: Projects (Enterprise)
description: Attribute usage to a project.
---

Use `--project-id ID` or `--project-name NAME` on `chat`, `infer`, `request`, direct harness launches, and supported `configure` commands. The flags are mutually exclusive and keep user authentication separate from cost attribution.

```sh
bifrost claude --project-name customer-alpha
bifrost infer responses --project-id PROJECT_ID --file request.json --stream
bifrost configure claude --project-name customer-alpha
bifrost auth print-token --format claude-desktop --project-id PROJECT_ID
```

<!-- generated:agent-projects -->
| Agent | Project launch | Project `configure` |
|---|---|---|
| Antigravity CLI | No | No |
| Claude Code | Yes | Yes |
| Codex CLI | Yes | Yes |
| GitHub Copilot CLI | Yes | Yes |
| Gemini CLI | Yes | No |
| Opencode | Yes | Yes |
| Pi | Yes | Yes |
<!-- /generated -->

Unsupported combinations return an error. The interactive chooser has no project selector. Native arguments belong after `--`; managed native settings can override generated settings. Desktop helper JSON contains a token and must not be logged or committed.
