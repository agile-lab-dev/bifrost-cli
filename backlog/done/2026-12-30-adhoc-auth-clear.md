# Plan: ad hoc `auth logout` and `auth clear-*` change no stored credential (#48)

Worktree `.worktrees/fix-adhoc-auth-clear`, branch `fix/adhoc-auth-clear`, from `origin/main` (444370b).

**Cause:** `resolveEnvironment` (`internal/command/root_environment.go`) leaves `Profile` nil for an ad hoc run but sets `ProfileID` to `default`, the ID of the launcher's context. `authLogout`, `clearAgentVirtualKeySelection` and `clearCredential` (`internal/command/auth.go`) use `ProfileID` without `requireNamedAuthContext`.

**Reproduced** with an in-memory store and a fake transport: all four commands delete `default` secrets. Also, with `BIFROST_AGENT_TOKEN` set, ad hoc `auth logout` sends the **stored** `default` access token to the `--base-url` host (`sessionauth.Authenticator.Logout` reads the store).

**Done when:** each command fails without a context, deletes nothing and sends nothing.

## Acceptance criteria
1. Given a `default` context with all secrets, when `--base-url URL auth <logout|clear-selection|clear-virtual-key|clear-management-key>` runs without a context, then it fails with `named context`, the store is unchanged and no request is sent.
2. Given `BIFROST_BASE_URL` instead of the flag, then the same.
3. Given `BIFROST_AGENT_TOKEN` or `BIFROST_SESSION_TOKEN`, when ad hoc `auth logout` runs, then it fails and sends no request.
4. Given `--context default --base-url URL`, or a selected context without `--base-url`, then the commands behave as before.

## Tasks
1. Test first: a table test for AC 1-3 in `internal/command/root_test.go`, next to `TestPersistentAuthRequiresNamedContext`. It fails. Existing tests cover AC 4.
2. `internal/command/auth.go`: start the three functions with `requireNamedAuthContext(env)`.
3. `website/src/content/docs/guides/contexts.md` § Precedence: `auth logout` and `auth clear-*` fail on an ad hoc run.
4. Add a `[fix]:` line to `changelog.md`.
5. Verify with `GOWORK=off go test ./internal/command`. CI runs the full gates.
6. Move the plan to `backlog/done/` and open the PR with `Closes #48`.

## Compatibility and risks
- Approved: the four commands now fail on an ad hoc run (breaking), with no fallback. Ad hoc `auth logout` can no longer revoke an environment token on the gateway.
- They also fail without `--base-url` when no context exists (URL from `config.json`), as `auth set-*` does.

## Scope
No ADR. Not changed: the `default` profile ID of ad hoc runs, and ad hoc `auth whoami`, which reads the stored `default` identity (#94).
