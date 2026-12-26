# Offer every gateway chat model in Pi and OpenCode (#34)

**Goal:** `configure` and launch of Pi and OpenCode list all gateway chat models. The selected model stays the default.

**Today:** both writers add only the selected model. `/v1/models` is already fetched for prices, and has token limits and a chat check.

## Approach
- Replace `harness.PriceLookup` with a lazy model lookup returning chat models with price and limits. Internal only: no CLI or config change.
- Rejected: a second lookup beside prices (two sources for one response).

## Behaviour
- Chat models only, plus the selected model even if it is not listed.
- OpenCode reconfigure mirrors the gateway: unlisted Bifrost models are removed, custom fields on remaining models are kept.
- Gateway price and limits overwrite existing values.

## Assumptions to check
- If the model list cannot be fetched, warn, write the selected model, and remove nothing from OpenCode. Pi keeps only the selected model, as today.
- `--model` rules do not change. With no model at launch, OpenCode still gets no provider.
- The missing-price warning covers only the selected model, to avoid one warning per model.

## Acceptance criteria
1. Given chat models A, B and embedding model E, when configuring either agent with `--model A`, then A and B are listed, E is not, and A is the default.
2. Same gateway, when launching either agent with model A: the temporary config lists A and B, and native files are unchanged.
3. Given an OpenCode Bifrost entry with stale model S and a custom field on B, when reconfiguring: S is removed and the field on B remains. Other providers are unchanged.
4. Given a failing `/v1/models`, when configuring or launching: it succeeds with a warning, model A is present, and existing OpenCode models remain.
5. Given a model with both limits: Pi gets `contextWindow` and `maxTokens`, OpenCode gets `limit.context` and `limit.output`. Without limits, none are written.
6. Given unpriced model B and priced selected model A: no warning, and B has no `cost`.
7. Given a selected model the gateway does not list, it is still written and is the default.
8. `unconfigure` restores the original files byte for byte.

## Tasks, in order
1. Check Pi and OpenCode limit fields against upstream docs; record in `HARNESS_SOURCES.md` (AC 5).
2. Model lookup in `apis`, `app`, `harness`, `runtime`, `command`, tests first (AC 4, 6).
3. Pi writer (AC 1, 2, 5, 7).
4. OpenCode writers; move the native writer to `opencode.go` for the 500-line limit (AC 1–5, 7).
5. Extend `scripts/testconfigure.py` (AC 1, 8); update README, ARCHITECTURE, changelog; run `scripts/check-full.sh`.

## Risks
- Mirroring deletes hand-added OpenCode models under Bifrost (accepted; `unconfigure` restores only the pre-Bifrost file).
- The list goes stale until `configure` is rerun. Launches refresh it.

**Out of scope:** other agents, a model filter flag.

**Branch:** builds on unmerged `feat/harness-model-costs`; I will branch `feat/multi-model` from it. On approval, this plan is saved to `backlog/2026-12-26-multi-model.md`.
