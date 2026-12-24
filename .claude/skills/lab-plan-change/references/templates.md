# Plan templates

Exact formats for the `lab-plan-change` steps. Load this when writing the plan; the
SKILL.md carries the flow.

## Step 4 — Impact

| Component | Impact | Files |
|---|---|---|
| <component from ARCHITECTURE.md> | <what changes> | `<path/to/files>` |
| <data model / public contract> | **<new required field — breaking>** | `<path/to/files>` |
| <extension point> | | `<path/to/files>` |
| Tests | <new suite> | `<path/to/tests>` |

Drop the rows that do not apply. Mark every row that changes a public contract as **breaking**.

## Step 4 — Risk

| Risk | Likelihood | Impact | Mitigation |
|---|---|---|---|
| | Low / Med / High | Low / Med / High | |

## Step 4 — Dependencies

- **Blocking** — what must exist before this can start.
- **External** — third-party library or service behaviour, environment config, an upstream system.
- **Internal** — another component that must change with it.

## Step 5 — Acceptance criteria

```markdown
### AC-1: <title>
**Given** <precondition>
**When** <action>
**Then** <observable result>
```

Rules:

- Every AC is pass/fail. If you cannot write a test for it, it is not an AC.
- Cover the happy path, the error cases, and the edge cases.
- Name the exact values: option keys, error types, column types — not "the right value".

## Step 7 — The plan file

`backlog/YYYY-MM-DD-<kebab-case-slug>.md`:

```markdown
# <Change title>

## Goal

<what is being asked, and why, in three lines>

## Current state

<what exists today, what it costs to leave it as is — with the KB notes or files that back it>

## Approach

<the chosen approach, and the alternatives that were rejected, with the reason>

## Impact

<impact table>

## Risks

<risk table>

## Acceptance criteria

<AC-1, AC-2, …>

## Tasks

- [ ] T1 — <what to build> — satisfies AC-1
- [ ] T2 — <what to build> (depends on T1) — satisfies AC-2, AC-3

## Out of scope

<what was deliberately excluded, so it is not silently added later>
```

## Step 7 — Approval

Present, in the reply and not only in the file:

- one-line scope,
- the number of tasks and which are blocking,
- the top two risks,
- anything that breaks backward compatibility,
- the open assumptions.

Then ask: **"Ready to proceed?"** and stop.
