# Issue 44: compatibility table, generated docs, Claude SSO configure

**Goal:** docs facts that Go knows come from Go (`go test` fails when stale), and `configure claude` uses SSO when signed in.
**Worktree:** `.claude/worktrees/plan-issue-44`. On approval this plan is saved to `backlog/2026-12-27-generated-docs-claude-sso.md`.

## Decisions to check
- With both a stored SSO session and a virtual key, SSO wins, as in one-off launches. **Behaviour change** on rerun of `configure claude`.
- SSO configure writes `apiKeyHelper` (`bifrost --context ID auth print-token`), removes `ANTHROPIC_AUTH_TOKEN`, stores no token.
- `BIFROST_AGENT_TOKEN` alone does not count: the helper needs the stored session.
- Claude only. Copilot also has a credential command; it stays virtual-key only.

## Tasks, in order
1. [x] Verify on real Claude Code that a `settings.json` helper works, and how it ranks against saved and launch credentials.
2. [x] `configure claude` with SSO, test first. Add ADR-0007. (AC 1-3)
3. [x] Compatibility table in `coding-agents.md`, with a VS Code row and precedence notes. Columns come from the predicates the code uses. Replace the SSO guide's credential table with a link. (AC 4)
4. [x] Generate the other Go-backed facts: Claude role names, files written per agent, launcher flags. (AC 5)
5. [x] Generate the launcher keys table. Needs one key registry in `ui/tui` that handling and docs share. (AC 5, 6)
6. [x] Generate the env variable and keyring kind lists in `ARCHITECTURE.md`. (AC 5)
7. [x] Update guides, `changelog.md`, `DOCS_GUIDELINES.md`, `testconfigure.py`; run `check-full.sh` and `check-docs.sh`.

## Acceptance criteria
- AC 1: signed in, `configure claude` writes the helper and no key or token, even if a virtual key exists.
- AC 2: no session: with a virtual key, output as today; with neither, an error naming `auth login` and `set-virtual-key`.
- AC 3: `unconfigure` restores the original bytes; reconfiguring between SSO and key leaves only the current credential.
- AC 4: table shows all agents and VS Code; `configure` + SSO is Yes only for Claude and VS Code (VS Code still needs a pasted key).
- AC 5: changing a source value without regenerating fails `go test`.
- AC 6: every launcher key behaves as before.

## Risks
- The helper stores the binary's absolute path; moving it, signing out or a custom state path breaks Claude until reconfigured.
- Task 1 may show the helper is ignored or outranked; I stop and ask.
- Task 5 is the only refactor of working UI code.

## Out of scope
- No Go source today: install steps, managed-settings paths, prose examples.
- Issues #40 and #42.

## Added after review
- Every `bifrost` example is parsed by the CLI's own parsers; names quoted in prose are checked.
- Each topic has one page; the others link to it.
- Claude launches keep project settings on top and honour `--setting-sources`.
