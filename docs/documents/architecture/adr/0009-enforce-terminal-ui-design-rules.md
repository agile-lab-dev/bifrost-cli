# ADR-0009: Enforce terminal UI design rules

**Date**: 2026-12-28
**Status**: accepted
**Deciders**: Antonio Murgia

## Context

Review of the launcher found defects that come from how the Bubble Tea code is written:

- `Update` runs I/O: the summary screen opens the browser and the dashboard inside the event loop.
- Model methods take a pointer receiver and change the model behind the value that `Update` returns.
- Escape keys and quit paths drop input the user typed, with no warning.

Bubble Tea's contract is that `Update` returns the new model and a `tea.Cmd` for any work. Nothing enforced it.

The Charm libraries are also imported from any package, although only `internal/ui` uses them.

[ADR-0002](0002-enforce-quality-gates-in-ci.md) requires every existing finding to be fixed, with no baseline.
Fixing the current violations here would change when the browser opens (from inside `Update` to a command), which is a behaviour change larger than this change.

## Decision

- `depguard` in `.golangci.yml` allows `github.com/charmbracelet` only under `internal/ui`. This is a third-party import rule, not the layering that ADR-0002 leaves to `ARCHITECTURE.md`.
- `guidelines_test.go` at the module root enforces two rules on the packages that import Bubble Tea:
  - models use value receivers;
  - `Update` functions, and the handler literals of type `func(T) (tea.Model, tea.Cmd)`, reach no I/O, process or network call through direct calls on their receiver or plain functions of the package.
  A fixture test proves that both checks detect a violation.
- The violations that exist today are listed in the test, each with a reason. This is a baseline, which ADR-0002 does not allow in general.
  It is accepted here because the fix changes behaviour. The list may only shrink: a fixed item must be deleted from it, and the test fails on any new violation.
- `agent-instructions/CODING_GUIDELINES.md` states the design rules, and marks which ones are enforced.

## Alternatives Considered

### Alternative 1: Fix the existing violations in this change
- **Pros**: no baseline, as ADR-0002 requires.
- **Cons**: the browser opens asynchronously, and the change grows beyond a guideline.
- **Why not**: it mixes a behaviour change into a guideline change. It is the follow-up.

### Alternative 2: Rely on review only
- **Pros**: no new test code.
- **Cons**: the same defects came from review and were not caught.
- **Why not**: a deterministic check costs less than the defects it stops.

### Alternative 3: Ban the call sites with `forbidigo`
- **Pros**: a configuration change only.
- **Cons**: `forbidigo` matches a call, not the function that calls it, so it cannot express "reached from `Update`".
- **Why not**: the rule is about reachability.

## Consequences

### Positive
- A new pointer-receiver model method or a new effect in `Update` fails the gate.
- Charm imports stay in `internal/ui`.

### Negative
- The allowlist is a baseline, which ADR-0002 rejects in general. Its entries must be removed as the code is fixed.
- The checks follow direct calls only. A function value read from a field or a table is not followed, so the handler literals are checked where they are written.

### Risks
- Name-based matching can mark a function impure through a same-named function of another type. Calls on the receiver are resolved to its type to limit this.
