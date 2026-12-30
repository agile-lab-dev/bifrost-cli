# Plan: `skills bump-all-version` sends its request body (#90)

Worktree `.worktrees/fix-bump-all-version-body`, branch `fix/bump-all-version-body`, from `origin/main` (5bdbc1c).

**Cause:** the action in `internal/command/resource_platform.go` sets neither `AcceptsBody` nor `NeedsBody`, so `resource.go` rejects `--body`.

**Done when:** `bifrost skills bump-all-version --body '{"bump":"patch"}'` sends `PUT /api/skills/all/version` with that body.

## Acceptance criteria
1. Given `--body '{"bump":"patch"}'`, when the command runs, then one `PUT` carries exactly that JSON.
2. Given no `--body` or `--file`, then it fails with `requires --body or --file` and sends nothing.
3. Given the generated site data, then the command reads `bifrost skills bump-all-version --body '<json>'`.

## Tasks
1. Tests first: add `skills bump-all-version` to `TestResourceActionsRequireTheirBody`, and add a test for AC 1. Both fail.
2. Set `AcceptsBody: true, NeedsBody: true` on the action.
3. Regenerate `website/src/data/reference.json` with `GOWORK=off go test ./internal/command -run DocsSite -update`.
4. Add a `[fix]:` line to `changelog.md`.
5. Verify with `GOWORK=off go test ./internal/command`. CI runs the full gates.
6. Move the plan to `backlog/done/` and open the PR with `Closes #90`.

## Compatibility and risks
- **Please confirm:** a call without a body now fails in the CLI instead of reaching the gateway. I propose no fallback, as #87 did for five other actions.
- The "body is required" claim comes from the issue's reading of the OpenAPI document. No live gateway was checked.
- The CLI does not validate the `bump` value; the gateway does.

## Scope
No ADR, no guide changes (no guide mentions the command). Other actions that may lack a required body are not audited.

On approval, this plan is also saved as `backlog/2026-12-30-bump-all-version-body.md` in the worktree.
