# ADR-0015: Load launcher checks in place

**Date**: 2026-12-30
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

Before its first frame the launcher waited, one after another, for the update check (up to 3 s), the agent versions (1.2 s)
and Enterprise SSO discovery (3 s). The terminal showed nothing. Then the gateway check (up to 5 s) kept Start disabled.

## Decision

The Ready screen opens before any of these answers. They run together as commands of the chooser
([ADR-0009](0009-model-launcher-choices-as-data.md)), and each answer fills in its own row, which shows a spinner until then.

- Start is highlighted first. Enter during the gateway check queues the start. An accepted or unreachable gateway lets it go
  ahead, and a rejection drops it, as [ADR-0010](0010-block-the-launcher-until-the-gateway-accepts-the-caller.md) decides.
  Any other key cancels it.
- The Enterprise SSO row stays when the gateway does not offer it, and says "not available", so no answer moves a row.
- A newer Bifrost version is a notice in the launcher. The dialog before it is gone.
- Known versions and SSO support stay on the screen when the launcher reopens, while they are asked again.

## Alternatives Considered

### Alternative 1: A loading screen before Ready
- **Pros**: Ready opens with every value known, and an update can be decided first.
- **Cons**: a wrong URL or key cannot be fixed meanwhile. It needs a skip key and a delay against flicker.
- **Why not**: Ready needs its checking state anyway, for URL and key edits. The speed comes from running the checks together.

## Consequences

### Positive
- The launcher shows at once, and the worst wait before an agent starts falls from about 12 s to about 5 s.

### Negative
- Values change while the user reads them.
- An update is easier to miss than in a dialog.
- Quitting before the update check answers does not cache it, so the next launch checks again.
