# Fix the 100% CPU busy loop in the macOS key readers

**Goal:** an idle agent on macOS costs about 0% CPU, both single-session and `--tabs`.

**Cause (reproduced):** macOS `/dev/tty` rejects read deadlines, so `Read` returns `EAGAIN` at once and both loops retry. 100,000 reads took 122 ms. `/dev/ttys002` accepted deadlines: 5 reads in 507 ms.

**Approach (chosen):** open the real terminal device instead of `/dev/tty`. Find it by matching the file (device and inode) under `/dev` and `/dev/pts`.
Rejected: `select(2)` (replaces the deadline logic), sleep on `EAGAIN` (keeps polling, delays keys).

## Acceptance criteria
- **AC-1** Given a pseudo-terminal, when its device path is looked up and opened non-blocking, then `SetReadDeadline` returns nil and an idle `Read` waits for the deadline.
- **AC-2** Given stdin opened from `/dev/tty` and stdout on a terminal, when looked up, then the stdout device is returned, never `/dev/tty`.
- **AC-3** Given no standard stream resolves to a device, when looked up, then the result is `/dev/tty` (today's behavior).
- **AC-4** Given an idle agent on macOS (`bifrost claude`, launcher, `--tabs`), then `ps -o %cpu` for bifrost stays below 5.
- **AC-5** Keys still reach the agent, the `--tabs` chooser gets every key, and the launcher loses none after the agent exits.

## Tasks
- [x] T1: failing tests for AC-1 to AC-3 in `internal/runtime`.
- [x] T2: lookup helper in a new `internal/runtime/tty_unix.go`; try stdin, stdout, stderr.
- [x] T3: use it in `pty.go` and `RunTabbed`; correct the `/dev/tty` comment in `tabmgr.go`.
- [ ] T4: changelog `[fix]` line, `scripts/check-full.sh`, manual check of AC-4 and AC-5 on macOS.

## Risks and assumptions
- If the lookup fails (AC-3), the busy loop remains. Expected to be rare.
- If only stdout or stderr resolves and it is another terminal, keys are read from the wrong one. This needs unusual redirection.
- No public contract changes, so no backward compatibility impact. Windows is untouched.

## Out of scope
- Other tab-mode input limitations listed in `docs/ARCHITECTURE.md`.

On approval: branch `fix/macos-tty-busy-loop`, and this plan is saved to `backlog/2026-12-27-macos-tty-busy-loop.md`.
