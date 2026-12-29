# Pi: keep credentials out of agent files and refresh SSO tokens

Issues [#65](https://github.com/agile-lab-dev/bifrost-cli/issues/65) and [#39](https://github.com/agile-lab-dev/bifrost-cli/issues/39).

Proposed plan, not yet approved. It replaces the `oauth` proposal in the description: Pi would save the access token in `auth.json`.

Covers #65 and #39. Part of #40.

## Goal

`bifrost pi` and `configure pi` use the SSO session when there is one, otherwise the virtual key.
Bifrost writes neither into a Pi file. A running Pi session keeps working after the access token expires.

**Done when:** a Pi session outlives its access token without a restart, and no file under Pi's agent directory,
temporary or not, holds a credential that Bifrost wrote.

## Decisions taken with the user

- Scope: Pi, plus `print-token` expiry (#39). Other agents keep their own issues.
- Virtual-key users get the same path: the key is read at run time from the keyring or `BIFROST_VIRTUAL_KEY`.

- Breaking changes are accepted.
- No warning about old plain-text keys: rerunning `configure pi` is enough.
- #39 (T1) ships first, in its own pull request.

## Current state

- A launch copies `auth.json` to a temporary directory and adds the token or key (`piPreLaunch`,
  `internal/harness/additionalagents.go`). The token is fixed for the process.
- `configure pi` needs a virtual key and writes it to `~/.pi/agent/auth.json`.
- `auth print-token` already refreshes under a lock, but calls `/v1/models` every time: about 360 ms (#39).
- Launches already prefer SSO. Nothing changes in the precedence rule.

## Approach

A small Pi extension, embedded in the binary, registers a complete `bifrost` provider. Its `apiKey.resolve` runs
`bifrost auth print-token --allow-virtual-key` before each model request and keeps the result in memory.
Models, URL and project headers stay in `models.json`.

Prototype on Pi 1.11.0 and 1.12.0 with a fake gateway:

| Finding | Consequence |
|---|---|
| `resolve` runs for every model request; a rotated token is used in the same session | No restart after expiry |
| `auth.json` stays `{}`; an old `bifrost` API key in it is ignored | Nothing to store |
| Without `apiKey` in `models.json`, 3 to 7 of 12 starts failed with "No models available" | Write the non-secret placeholder `bifrost-extension`; then 12 of 12 |
| A copy in `extensions/` beats one loaded by a launch | A launch passes its command in an environment variable, which both copies obey |
| The launch layout below succeeded in 48 of 48 runs | |
| When the helper fails, Pi shows its error text | The user sees `run 'bifrost auth login'` |

**Launch:** write the extension into the temporary directory and list it in the temporary `settings.json`, so child Pi
processes load it too. Also pass `-e`, so `--no-extensions` still works. Link `auth.json` instead of copying it.
Set no `OPENAI_API_KEY`.

**Configure:** write `extensions/bifrost-auth.ts` with the command and context ID. Do not touch `auth.json`.

**Expiry:** keep `{token hash, expires_at, checked_at}` in a new keyring entry. `print-token` returns the token without a
request while more than 2 minutes remain and the last check is under 5 minutes old. The hash ties the entry to its token.

### How it works

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant B as bifrost (launch or configure)
    participant P as Pi + Bifrost extension
    participant H as bifrost auth print-token
    participant K as Keyring
    participant G as Gateway

    U->>B: bifrost pi, or configure pi
    B->>P: write extension, models.json, settings.json (no credential)
    Note over B,P: Launch uses a temporary directory and starts Pi.<br/>Configure writes to ~/.pi/agent, the user starts Pi later.

    loop every model request
        P->>H: resolve: print-token --allow-virtual-key
        H->>K: read session, expiry entry, virtual key
        alt SSO token fresh (over 2 min left, checked under 5 min ago)
            H-->>P: access token, no gateway request
        else SSO token near expiry, rejected, or due for a check
            H->>G: check /v1/models, or refresh under lock
            alt accepted or refreshed
                G-->>H: ok, or new token pair
                H->>K: store tokens and expiry entry
                H-->>P: access token
            else session cannot be refreshed
                G-->>H: rejected
                H-->>P: error: run 'bifrost auth login' (no key fallback)
            end
        else no SSO session, virtual key available
            H-->>P: virtual key (from keyring or BIFROST_VIRTUAL_KEY)
        end
        opt a credential was returned
            P->>G: model request with that credential, kept in memory only
            G-->>P: response
        end
    end
```

### Rejected

- **`oauth` provider, as #65 proposes:** Pi saves the access token in `auth.json`. It also refreshes when under
  5 minutes remain, so an expiry one minute ahead would refresh on every request.
- **`"!command"` in `auth.json` or `models.json`:** Pi caches the output for the process, so there is no refresh.

## Impact

| Component | Impact | Files |
|---|---|---|
| CLI contract | New flag `auth print-token --allow-virtual-key`; default output unchanged | `internal/command/auth.go`, `root_credentials.go` |
| Keyring | New kind `agent-token-expiry` | `internal/secrets`, `internal/sessionauth` |
| Pi harness | Extension, placeholder, no credential | `internal/harness/additionalagents.go`, `native_config.go`, `harness.go`, new `pi_auth.ts` |
| Launch | Helper command for both credential types; new internal environment variable | `internal/runtime/runtime.go`, `internal/envvar`, `internal/app/app_launch.go`, `internal/command/infer.go` |
| Configure receipt | **Breaking:** the Pi file list replaces `auth.json` with the extension | `internal/command/agentconfig*.go`, `configurehelper.go` |
| Docs | Compatibility and refresh tables, SSO guide, sources, architecture, new ADR-0012 | `website/`, `docs/`, `HARNESS_SOURCES.md`, `changelog.md` |

### Compatibility, accepted on 2026-12-29

1. A configured Pi needs the `bifrost` binary and an unlocked keyring (or the variable) at run time.
2. Pi before 0.81.0 (July 2026) no longer works, because it cannot register a complete provider.
3. An existing `configure pi` keeps its plain-text key until the user reruns it. There is no automatic migration.
4. Starting the configured Pi with `--no-extensions` has no credential.

## Risks

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| Pi changes its extension API or startup order | Med | High | Opt-in test against a real Pi; record tested versions |
| A token revoked early is returned for up to 5 minutes | Low | Med | Accepted in #39; the 5-minute check recovers |
| The binary moves and the saved command breaks | Low | Med | Same limit as Claude (ADR-0007); documented |
| Not tested on Windows or with a real SSO gateway | Med | Med | The command runs without a shell; T7 checks a real gateway |

## Acceptance criteria

### AC-1: No request while the token is fresh
**Given** a token with 10 minutes left, checked 1 minute ago
**When** `auth print-token` runs
**Then** it prints the token and sends no gateway request.

### AC-2: Refresh near expiry
**Given** a token with 1 minute left
**When** two `print-token` processes run together
**Then** both print the new token and the gateway sees one refresh.

### AC-3: Recheck and unknown expiry
**Given** a last check over 5 minutes old, no expiry entry, or an entry for another token
**When** `print-token` runs
**Then** it calls `/v1/models` as today, and a rejected token is refreshed.

### AC-4: Virtual-key fallback
**Given** no SSO session and a virtual key
**When** `print-token --allow-virtual-key` runs
**Then** it prints the key. Without the flag it fails as today.

### AC-5: An ended session does not fall back
**Given** a stored SSO session that cannot be refreshed, and a virtual key
**When** `print-token --allow-virtual-key` runs
**Then** it fails, prints no key, and names `bifrost auth login`.

### AC-6: Launch leaves no secret
**Given** an SSO session or a virtual key
**When** `bifrost pi` runs
**Then** no file Bifrost writes in the temporary directory holds the credential, and it is not in `OPENAI_API_KEY`.

### AC-7: Session outlives the token
**Given** a running Pi whose token expires between two model requests
**When** it sends the second one
**Then** that request carries the refreshed token.

### AC-8: Launch beats configure
**Given** Pi configured for context A
**When** `bifrost --context B pi` runs
**Then** every request uses context B's gateway and credential.

### AC-9: Ad hoc gateway
**Given** `--base-url` without a context, `BIFROST_VIRTUAL_KEY`, and stored credentials in the default context
**When** `bifrost pi` runs
**Then** Pi sends the variable's key and never the stored credentials.

### AC-10: Configure with SSO or a key
**Given** either credential
**When** `configure pi --model p/m` runs
**Then** `auth.json` is byte-identical, the extension exists, and no written file or new receipt holds the credential.
With neither credential it fails and changes nothing.

### AC-11: Unconfigure
**Given** a Pi configured by this version
**When** `unconfigure pi` runs
**Then** the three files return to their original state, and `auth.json` is untouched.

### AC-12: Reconfigure an older setup
**Given** a receipt from an older version, and another provider's token that Pi has since changed in `auth.json`
**When** `configure pi` runs without `--force`
**Then** only the `bifrost` entry of `auth.json` changes: it is removed, or set back to the user's original one.
The receipt no longer holds `auth.json`.

### AC-13: Undo an older setup
**Given** a receipt from an older version
**When** `unconfigure pi` runs without a reconfigure first
**Then** it restores the files as today.

## Tasks

Test first in each. T1 and T2 block the rest.

- [ ] T1: store and read the expiry entry at sign-in, refresh and logout; use it in `print-token` (AC-1, 2, 3)
- [ ] T2: `--allow-virtual-key` (AC-4, 5)
- [ ] T3: the embedded extension and the Pi config writer without a credential (depends on T2; AC-6, 10)
- [ ] T4: launch: command variable, temporary settings, `-e`, linked `auth.json`, no context for ad hoc URLs
  (depends on T3; AC-6, 7, 8, 9)
- [ ] T5: configure, receipts and migration (depends on T3; AC-10, 11, 12, 13)
- [ ] T6: extend `scripts/testconfigure.py`, including the opt-in test with a real Pi (AC-7, 8)
- [ ] T7: check launch, configure and an expired token by hand on a real SSO gateway
- [ ] T8: docs, generated blocks, changelog, ADR-0012

## Out of scope

- Other agents (#66, #67, #69, #70, #71).
- `/login` inside Pi, and opening the browser when a session ends.
- Pi receipts from other contexts, and secrets already in old receipts until the user reconfigures or unconfigures.

