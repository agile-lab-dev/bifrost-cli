# Issue 63: disable the launcher until the gateway accepts us

**Done when:** on a gateway that rejects `/v1/models`, no agent can start and the user sees how to authenticate.

## Your decisions
- Authentication is verified by the gateway. Keyless gateways keep working.
- Launcher greys out rows. 401/403 disables them; other errors only warn.
- Direct run is covered too; `--skip-verify` still bypasses the check.

## Design
- Probe `/v1/models` with the existing credential rules: 401/403 or an unrefreshable SSO session means rejected.
- The probe is a `tea.Cmd` (ADR-0009), run when the chooser opens and after a URL or virtual key change. 5 s timeout.
- Disabled while rejected or checking: Harness, Model, Claude models, Worktree, Start, and keys `h` `m` `c` `w`.
- Still active: URL, virtual key, SSO, dashboard, docs, issues, star, quit.
- First run: a rejection after the virtual key step goes to the greyed Ready screen.
- The probe also reports SSO support, so `a` works on an unsaved URL; sign-in already saves first.
- Direct run already fails on rejection; only its hint gains the `bifrost auth set-virtual-key --stdin` command.

## Tasks, in order (test first)
1. Confirm a real gateway with enforced auth returns 401/403 on a keyless `/v1/models`.
2. `internal/app`: classify the probe result (AC 1-4).
3. `internal/ui/tui`: auth state, disabled rows, guidance, first-run path (AC 1-7).
4. `internal/command`: extend the hint (AC 8-9).
5. Update launcher docs, getting started, `ARCHITECTURE.md`; add ADR-0010.

## Acceptance criteria
1. Given no credential and a 401, when Ready opens, then the listed rows and keys do nothing and the hint names `v` (and `a` if offered).
2. Given a keyless gateway answering 200, then everything is enabled.
3. Given a wrong key or an expired SSO session, then rows are disabled.
4. Given a timeout or 500, then rows are enabled and a warning shows.
5. Given disabled rows, when a valid key is entered, then they enable without restarting.
6. Given a first run on an SSO gateway, then `a` signs in and the rows enable.
7. Given an unsaved URL, then the SSO token is never sent to it.
8. Given a rejection, `bifrost claude` starts nothing and the error names both ways to authenticate.
9. Given `--skip-verify`, `bifrost claude` behaves as today.

## Risks
- If a gateway lists models without auth but rejects inference, we will not detect it (task 1).
- Breaking: users with a bad credential can no longer start an agent from the launcher.
- Start waits up to 5 s on a slow gateway.
