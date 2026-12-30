# Launcher redesign: Ready at once, checks load in place

**Done when:** `bifrost` draws Ready before any network or agent-version wait, with `Start` highlighted, and fits 80x24.

## Behaviour
- The separate loading screen, its 150 ms delay and its `esc` skip are dropped from the draft.
- Update check, agent versions, SSO discovery and gateway check run together. Worst case falls from about 12 s to about 5 s.
- Each pending value shows a spinner in its own row. The SSO row keeps its place, so nothing jumps.
- Enter on `Start` during the gateway check queues it: "starting when ready". Accepted or unreachable launches; rejected cancels (ADR-0010).
- Any other key cancels the queued start, then does its normal job.
- An update shows as the existing notice in Ready, with `y` to install. The dialog before the launcher goes away.
- After an agent session, old versions and SSO state stay visible while they refresh.
- First run still opens on the URL entry. Agent versions load behind it.

## Ready screen

```
  ◖◯  BIFROST CLI  ·  by agilelab           v1.4.0 (c2365a9)
  ────────────────────────────────────────────────────────────

    ▶  Start Claude Code    ↵ enter

  AGENT ──────────────────────────────────────────────────────
  h  Harness         Claude Code 2.1.0
  m  Model           claude-opus-5-6
  c  Claude models   2 set
  w  Worktree        none

  GATEWAY ───────────────────────────── ~/.bifrost/config.json
  u  Base URL        https://gw.example.com  ● connected
  a  Enterprise SSO  signed in as antonio
  v  Virtual key     sk*******a1f

  MORE ───────────────────────────────────────────────────────
  d Dashboard   r Docs   i Report issue   s Star
  x Quit & Save   q Quit & Discard

  ↑↓ move   enter select   letters jump
```

- Start is a solid teal button; dimmed while checking, struck through when rejected.
- Key letters are teal. The highlighted row is bold with a teal `▌` at its left edge.
- Gateway dot: green connected, grey checking, orange unreachable, red rejected.
- Below about 62 columns the version goes first, then MORE wraps.
- Unchanged: keys, save rules, plain Apple Terminal layout.

## Steps, test first
**Pull request 1: loading**
1. `internal/app`: pass versions, SSO and update to the chooser as functions, not finished values -> verify: with blocked fakes, the chooser still opens.
2. `internal/ui/tui`: run them as `tea.Cmd`s from `Init` (ADR-0009), with spinners in rows -> verify: tests for pending, done and failed values.
3. `internal/ui/tui`: queued start -> verify: tests for accepted, unreachable, rejected and cancelled.
4. `internal/app`: replace the update dialog with the notice -> verify: rewritten `run_update_test.go`; a late result still saves the version cache.
5. New ADR, `ARCHITECTURE.md`, launcher docs, changelog.

**Pull request 2: layout**
1. `internal/ui/logo`: one-line logo replaces the box and its GitHub URL on every screen, first run included -> verify: light and dark tests.
2. `internal/ui/tui`: sections, Start button, dot -> verify: tests at 80x24 and 50 columns.
3. Launcher docs and changelog.
