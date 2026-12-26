# ADR-0004: Price Claude Code through a printed managed settings snippet

**Date**: 2026-12-26
**Status**: accepted
**Deciders**: CLI maintainers

## Context

Claude Code prices tokens from its built-in list, so costs of gateway models are wrong. It reads
`modelPricing` only from managed settings, which need admin rights, or from a host application.

## Decision

Bifrost prints a `modelPricing` snippet built from the gateway's `/v1/models` prices. An admin adds it to
Claude Code's managed settings. Bifrost does not write that file. The cache-write price is
`input_cache_write`, or the input price without one, so that costs err towards over-reporting.
Existing setups are not migrated.

## Alternatives Considered

### Alternative 1: Pass prices at launch with the host-managed flag
- **Pros**: automatic, no admin rights.
- **Cons**: `CLAUDE_CODE_PROVIDER_MANAGED_BY_HOST=1` stops `apiKeyHelper` from working (tested on 2.1.358),
  drops values from the `env` block of `settings.json`, and is meant for embedding applications.
- **Why not**: SSO launches fail with `Not logged in`.

### Alternative 2: Document the limit
- **Pros**: no code.
- **Cons**: costs stay wrong.
- **Why not**: does not give correct stats.

## Consequences

### Positive
- SSO and virtual-key sign-in are unchanged.
- The prices also apply to plain `claude`.

### Negative
- The install is manual and needs admin rights.
- The prices go stale until the snippet is generated and installed again.

### Risks
- A higher-priority managed source, such as an MDM policy, can override the file.
- The managed settings file itself is untested; verify it with `/cost` after installing.
