# Plan: `bifrost configure vscode` ([#3](https://github.com/agile-lab-dev/bifrost-cli/issues/3))

Status: implemented 2026-12-24. The agent-mode check in step 5 is still to do.

## Findings

Checked 2026-12-24 against a test gateway and VS Code 1.151.1.

- `/v1/models` returns `max_input_tokens` for all 7 models. `max_output_tokens` is missing for the 2 embedding models only.
- It returns no model type, modality, capability, `name` or `supported_methods`.
- Upstream providers that fill `supported_methods` use `chat_completion`, `chat` or `generateContent` for chat.
- VS Code requires `maxInputTokens` and `maxOutputTokens` on every model.
- VS Code does **not** prompt for an unused secret reference. The request fails with `502 authentication is required`.
- `Update API Key` in `Manage Language Models` sets the key. It **replaces the reference** in `apiKey` and reorders keys.
- `chatLanguageModels.json` is a JSONC array. Entries carry a `settings` key that holds per-model choices.
- The hand-made `Bifrost` entry had 7 models, including the 2 embedding models.

## Design

- `vscode` is not in the harness registry (`harness.all`): that adds a launcher row. `configureHarness` and `unconfigureHarness` branch on it.
- The writer is `internal/harness/vscode.go`. Model listing and receipts are `internal/command/vscode.go`.
- `--model` is repeatable. `BIFROST_MODEL` and the context default model are ignored.
- Models are listed with the SSO session or the virtual key. Neither is written.
- Each model is listed by ID, with `toolCalling: true` and `vision: true`. Text-only models fail on images.
- Skip a model without both token limits, or whose `supported_methods` has no chat method. Print the skipped IDs.
- On a new secret reference, print the `Update API Key` steps. Without a virtual key, also print and open
  `<gateway>/workspace/governance/virtual-keys`. `--no-browser` prints only.
- Reject `--project-id` and `--project-name`.
- File: `Code/User/chatLanguageModels.json` under `os.UserConfigDir`. Keep other providers as raw JSON, the file mode and
  symlinks. Do not write if nothing changes. Comments are lost on write. A malformed file stays untouched.
- In the `Bifrost` entry, keep `apiKey` and `settings`. Regenerate the rest. Sort models by ID.
- The receipt stores only the original `Bifrost` entry, or its absence. A rerun keeps the first original.
- `configure` and `unconfigure` refuse a `Bifrost` entry edited since `configure`, unless `--force`. They ignore
  `apiKey` and `settings` in that comparison.
- `unconfigure` restores the original entry with the current `apiKey` and `settings`, or removes the entry if there was none
  ([ADR-0001](../../docs/documents/architecture/adr/0001-restore-vscode-configuration-per-entry.md)).
- Warn when the provider moves to another gateway, because its key moves with it.
- The file is shared. `configure vscode` refuses while another context holds a receipt for it.

## Steps

1. Manual check of the key prompt: failed. `Update API Key` passed.
2. Failing tests, then the `scripts/testconfigure.py` case: done.
3. `vscode.go` and `agentconfig.go`: done.
4. `README.md`, `HARNESS_SOURCES.md`, `docs/ARCHITECTURE.md`, `changelog.md`, ADR: done.
5. `scripts/check-full.sh`: done. Agent mode in VS Code with the configured file: **not done**, needs a person.
