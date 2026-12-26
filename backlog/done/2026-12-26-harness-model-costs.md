# Give each harness the gateway's model prices

## Goal

Cost stats in each harness match the gateway's prices (`/v1/models`, field `pricing`, USD per token).
Done when 1M input plus 1M output tokens show `prompt × 1M + completion × 1M`.

## Current state

- OpenCode 1.18 and Pi 1.11 accept per-model prices. Bifrost writes none, so they show $0.
- Claude Code 2.1 accepts prices only from managed settings. Unknown models get a fallback price:
  $24 for 1M plus 1M tokens of GLM in a test, against $0.70 at gateway prices.
- No price setting was found in Codex, Gemini CLI, Antigravity or VS Code (packages and binaries checked).
- `apis.ModelEntry` does not parse `pricing`.

## Approach

- OpenCode and Pi: fetch the selected model's price at launch and `configure`, and write it in USD per
  million tokens. No hardcoded price table, because it would go stale.
- Claude Code: print a `modelPricing` snippet for an admin to install
  ([ADR-0004](../../docs/documents/architecture/adr/0004-price-claude-code-through-a-managed-settings-snippet.md),
  which also records the rejected alternatives).
- The cache-write price is `input_cache_write`, or the input price without one. Existing setups are not migrated.

## Impact

| Component | Impact | Files |
|---|---|---|
| `apis` | Parse `pricing` | `internal/apis/models.go` |
| `harness` | Write `cost`; price passed to `PreLaunch` and `WriteNativeConfig` (internal signatures) | `internal/harness/` |
| `runtime`, `app`, `command` | Fetch the price and put it in `LaunchSpec` | `internal/runtime/`, `internal/app/`, `internal/command/` |
| CLI (public contract) | New command `bifrost models claude-pricing` | `internal/command/` |
| Tests | Unit tests; golden files may change | `internal/command/testdata/` |

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| The snippet goes stale or an MDM policy overrides it | Med | Med | Document; verify with `/cost` |
| OpenCode 2.x uses another cost format | Med | Low | Check in T3; skip 2.x if it differs |
| The gateway does not report cached tokens, so they are billed as input | Low | Low | Check with one real request |

## Acceptance criteria

### AC-1: Pi prices
**Given** a priced model **When** `bifrost pi` or `configure pi` runs **Then** `models.json` has
`cost.input`, `output`, `cacheRead` and `cacheWrite` equal to the per-token price × 1e6.

### AC-2: OpenCode prices
**Given** a priced model **When** `bifrost opencode` or `configure opencode` runs **Then** the config has
`cost.input`, `output`, `cache_read` and `cache_write` equal to the per-token price × 1e6.

### AC-3: No cache-read price
**Given** no `input_cache_read` **When** costs are written **Then** cache read uses the input price.

### AC-3b: Cache-write price
**Given** `input_cache_write` **When** costs are written **Then** cache write uses it, and the input price without it.

### AC-4: No price available
**Given** no or unparsable pricing, or a failed fetch **When** a launch or `configure` runs **Then** no
`cost` is written, a warning prints and the command still succeeds.

### AC-5: Existing OpenCode model
**Given** an existing model entry **When** `configure opencode` runs **Then** `cost` is updated and other keys are kept.

### AC-6: Both launch paths
**Given** a priced model **When** it is launched from the launcher or directly **Then** the same prices are written.

### AC-7: Claude Code snippet
**Given** priced gateway models **When** `bifrost models claude-pricing` runs **Then** stdout is JSON
`modelPricing.overrides` with one row per priced model: `input`, `output`, `cacheRead`, `cacheWrite`,
`cacheWrite5m` and `cacheWrite1h`, in USD per million tokens.

### AC-8: Snippet failure
**Given** no priced model or a failed fetch **When** the command runs **Then** it exits non-zero with an
error and prints no JSON.

## Tasks

Tests first in each task.

- [x] T1 — Parse `pricing` in `apis` — satisfies AC-3, AC-4
- [x] T2 — Pass the price into `PreLaunch`, `WriteNativeConfig` and `LaunchSpec` (depends on T1) — satisfies AC-4
- [x] T3 — Write costs in the Pi and OpenCode writers (depends on T2) — satisfies AC-1, AC-2, AC-5
- [x] T4 — Fetch the price in `command` and `app` (depends on T2) — satisfies AC-4, AC-6
- [x] T5 — Add `bifrost models claude-pricing`; print the per-OS install path to stderr (depends on T1) —
  satisfies AC-7, AC-8. Follow the one-time golden file rule in `AGENTS.md`.
- [x] T6 — Update `README.md` (include the install path), `HARNESS_SOURCES.md` and `changelog.md`;
  run `scripts/check-full.sh`

## Out of scope

- Prices for Codex, Gemini CLI, Antigravity and VS Code.
- Prices for models other than the selected one in OpenCode and Pi.
- Writing Claude Code's managed settings file.
- Repricing past sessions.
