# Require `--yes` for every operation the spec marks destructive

## Goal

Issue #53. Done: every operation marked `x-bifrost-destructive` or `x-cli-destructive`, and
`redeliverWebhook`, needs `--yes` through both `api call` and its resource action.

## Current state

- `internal/operations/gen/main.go` reads only `x-cli-destructive`. The public spec uses `x-bifrost-destructive`.
- Run without `--yes`: `reauthorizeMCPClient`, `reregisterMCPClient`, `deactivateAccessProfile`,
  `deactivateAccessProfileLegacy`, `propagateAccessProfile`, `propagateAccessProfileLegacy`,
  `recalculateLogCosts`, `flushVaultCache`.
- Resource actions with the same gap: `mcp-clients reauthorize`, `mcp-clients reregister`,
  `access-profiles propagate`, `access-profiles deactivate`, `logs recalculate-cost`.
- `redeliverWebhook` has no marker in the spec. `webhooks redeliver` needs `--yes`, `api call` does not.

## Approach

1. Read `x-bifrost-destructive` in `openAPIOperation`; either marker or DELETE or the ID list makes it destructive.
2. Add `redeliverWebhook` to `destructiveOperationIDs`.
3. Set `Destructive: true` on the five resource actions.
4. Add a test that each resource action and its catalog operation agree on `Destructive`.

Rejected: derive the resource flag from the catalog at run time. Larger change, and catalog gaps exist.

## Tasks

1. Failing tests: generator reads `x-bifrost-destructive` (AC-1); consistency and refusal tests in `command` (AC-2 to AC-4).
2. `gen/main.go`, then `go generate ./internal/operations` (fetch `openapi.json` first).
3. `resource_core.go` (`propagate`, `deactivate`), `resource_platform.go` (`recalculate-cost`, `reregister`, `reauthorize`).
4. `go test ./internal/command -run Docs -update` (`website/src/data/reference.json`).
5. `changelog.md` `[fix]` line marked breaking; `docs/ARCHITECTURE.md` "Operation" names both markers.

## Risks

| Risk | Mitigation |
|---|---|
| Scripts running these commands without `--yes` now fail | Release before the RC, mark breaking in the changelog |
| Upstream marks a new operation destructive with no resource flag | Consistency test fails in the drift workflow |

## Acceptance criteria

- **AC-1** Given a non-DELETE operation with `x-bifrost-destructive: true`, when the catalog is generated,
  then it is `Destructive`.
- **AC-2** Given any of the eight operations above or `redeliverWebhook`, when `api call` runs without `--yes`
  or `--dry-run`, then it fails naming `--yes` and sends no request.
- **AC-3** Given any of the five resource actions, when run without `--yes` or `--dry-run`, then the same.
  A missing required body is still reported first.
- **AC-4** Given every resource action with a catalog operation, then both agree on `Destructive`.
- **AC-5** Given `--yes` or `--dry-run`, then behaviour is unchanged.
