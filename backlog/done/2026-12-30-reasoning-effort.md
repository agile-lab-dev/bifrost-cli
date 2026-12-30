# Reasoning effort levels for VS Code and Copilot CLI (#32)

**Done:** both model pickers offer effort levels, and the picked level reaches the gateway.

## Approach
- Per model, use the gateway's `reasoning.supported_efforts`, verbatim.
- If absent or empty, every chat model gets `none, minimal, low, medium, high, xhigh, max`.
- VS Code: `supportsReasoningEffort` on each model in `chatLanguageModels.json`.
- Copilot: `capabilities.supports.reasoning_effort` in `providers.json`, for both `configure` and launch.
- No new flag. Additive only: a rerun adds the field and keeps VS Code `settings`.

## Verified
- VS Code 1.151.1, from its bundle: reads that field and sends `reasoning_effort`. Not run live.
- Copilot, against a fake gateway: the picker shows the levels and sends the picked one. `--version` says 1.0.129; the TUI banner said 1.0.128.
- Copilot: a saved `effortLevel` was not sent in my probes. No level was sent until one was picked.

## Risks
- **VS Code will send `medium` by default** (`high` for Claude models), where it sends nothing today. On GLM-5.3-Flash, `medium` behaves like `max`.
- A model without reasoning also gets levels, so VS Code may send it `medium` and the provider may reject the request. Untested.
- Not every level is distinct for every model (issue measurements).

## Tasks
1. `apis.ModelEntry`: parse `reasoning.supported_efforts`; add `Efforts()` with the fallback. (AC1, AC2)
2. VS Code: `VSCodeModel.SupportsReasoningEffort`, filled in `listVSCodeModels`. (AC1, AC2)
3. `harness.Model.Efforts`, filled in `app/models.go`, written by `CopilotProviders.NewEntry`. (AC3, AC4)
4. Docs: VS Code and coding-agents guides, `HARNESS_SOURCES.md`, `changelog.md`.
5. Move this plan to `backlog/done/` with the PR.

## Acceptance criteria
- **AC1:** Given a chat model reporting `["low","high"]`, when `configure vscode` runs, then its entry lists exactly those.
- **AC2:** Given no `reasoning`, no `supported_efforts` or an empty list, then the entry lists all seven.
- **AC3:** Given the same two cases, when `configure copilot` or `bifrost copilot` runs, then `providers.json` holds the matching list.
- **AC4:** Given the model list is unavailable, when Copilot is set up, then the selected model is written without levels, and existing entries are kept.
- **AC5:** Given a configured VS Code with a chosen effort in `settings`, when `configure vscode` reruns without `--force`, then it succeeds and keeps the choice.
- **AC6 (manual, real gateway):** a level picked in each app appears in the request, and one non-reasoning chat model (if listed) still answers.

**Not covered:** Claude Code, Codex, Pi, OpenCode, Antigravity.
