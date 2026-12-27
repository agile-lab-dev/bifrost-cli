# Keep Pi's Bifrost models when the model list is unavailable

## Goal

Fix issue #49. When the gateway's model list is unavailable, `bifrost configure pi` must keep the
configured Bifrost models and add the selected one, as OpenCode and Copilot CLI do.

## Current state

`writePiConfig` (`internal/harness/additionalagents.go`) rebuilds the `bifrost` provider and ignores the
`listed` result of `ModelLookup.Find`. Without a list, `Find` returns only the selected model, so every other
model is lost. `CopilotProviders.NewEntry` (`internal/harness/copilot.go`) already has the wanted behavior:
unless the list is complete, it keeps the current entries and appends the selected model if missing.

The warning in `internal/app/models.go`, shared by the three agents, says `only "p/m" is set up`. That is
already wrong for OpenCode and Copilot CLI.

## Approach

In `writePiConfig`, when `listed` is false, start from the entries in the previous `bifrost` provider and
append the selected model only if no entry has its `id`. Kept entries are not changed. With a list, the
models are still replaced. The rest of the provider is rebuilt as today.

Decided with the user:

- Kept entries stay unchanged, including a model's own `baseUrl` and `headers`. Rejected: removing both, which
  would keep requests on the configured gateway.
- The shared warning is reworded.

Rejected: a merge helper shared with Copilot CLI. The two entry types differ (`any` and `json.RawMessage`).

## Impact

| Component | Impact | Files |
|---|---|---|
| `harness` | Pi keeps its models without a list; the comment on stale per-model fields is corrected | `internal/harness/additionalagents.go` |
| `app` | Warning text | `internal/app/models.go` |
| Tests | New Pi cases, warning assertion | `internal/harness/models_test.go`, `internal/app/models_test.go` |
| Docs | Sentence about Pi, changelog line | `website/src/content/docs/guides/models-and-pricing.md`, `changelog.md` |

No signature, schema, flag or config key changes. `unconfigure` still restores the original files.

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| A kept model with its own `baseUrl` or credential `headers` keeps using an old gateway or key | Low: Bifrost never writes these fields | Med | Accepted by the user; a `configure` with the list available removes them |
| After a change of gateway without a list, kept models may not exist on the new one | Low | Low | The warning is printed; rerun `configure` when the list is available |

## Acceptance criteria

### AC-1: Models are kept without a list
**Given** `configure pi` ran with a list of `p/a` and `p/b`
**When** it runs again with `p/z` selected and the list unavailable
**Then** the models are the unchanged `p/a` and `p/b` entries, then `{"id":"p/z","name":"p/z"}`, and `defaultModel` is `p/z`

### AC-2: A selected model that is already configured is not duplicated
**Given** `configure pi` ran with a list of `p/a` (with token limits) and `p/b`
**When** it runs again with `p/a` selected and the list unavailable
**Then** the models are the same two entries, and `p/a` keeps its limits

### AC-3: An available list still replaces the models
**Given** the `bifrost` provider has a model `p/stale`
**When** `configure pi` runs with a list of `p/a` and `p/b`
**Then** the models are only `p/a` and `p/b`

### AC-4: A launch keeps the models in its temporary copy
**Given** `configure pi` ran with a list of `p/a` and `p/b`
**When** `bifrost pi` launches with `p/z` selected and the list unavailable
**Then** the temporary `models.json` has `p/a`, `p/b` and `p/z`, and the native file is unchanged

### AC-5: The warning is accurate
**Given** the list is unavailable
**When** models are looked up for `p/m`
**Then** stderr has `warning: gateway models unavailable, configured models are kept and "p/m" is added if missing: <error>`

## Tasks

- [x] T1: Add tests for AC-1 to AC-5; AC-1, AC-2, AC-4 and AC-5 fail, AC-3 passes as a regression guard
- [x] T2: Keep the previous entries in `writePiConfig` when the list is unavailable (depends on T1): AC-1 to AC-4
- [x] T3: Reword the warning in `internal/app/models.go` (depends on T1): AC-5
- [x] T4: In `models-and-pricing.md`, say that without a list Bifrost warns, keeps the configured models and adds
  the selected one if missing; add a `[fix]` line to `changelog.md`
- [x] T5: Run `scripts/check-full.sh` and `scripts/check-docs.sh` (depends on T2 to T4)

## Out of scope

OpenCode and Copilot CLI merge behavior, and refreshing prices or limits without a list.
