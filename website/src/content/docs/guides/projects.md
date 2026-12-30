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

<!-- generated:agent-projects -->
| Agent | Project selection |
|---|---|
| Antigravity CLI | No |
| Claude Code | Yes |
| Codex CLI | Yes |
| GitHub Copilot CLI | Yes |
| Opencode | Yes |
| Pi | Yes |
<!-- /generated -->

Unsupported combinations return an error. The launcher takes the same two flags and has no project menu. Native arguments belong after `--`; managed native settings can override generated settings. Desktop helper JSON contains a token and must not be logged or committed.
