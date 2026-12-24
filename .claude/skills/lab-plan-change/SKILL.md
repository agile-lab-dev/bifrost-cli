---
name: lab-plan-change
description: "Use before writing code for any change that touches more than one file, alters a public contract, or changes a schema — when the user says 'plan', 'design this', 'how should we build', or hands over a feature or a non-trivial bug. Produces an approved, written plan with testable acceptance criteria before implementation starts."
---

# Plan a change

Plans are cheap, implementations are not. A wrong plan is discarded in seconds; a wrong
implementation is carried all the way to review.

## Does this need a plan?

| The change | What to do |
|---|---|
| Touches **one file**, no public contract, no schema, no config model | No plan. State in one line what you will change and how you will verify it, then build. |
| Anything else | Full plan, written to `backlog/`, approved before any code. |

"Public contract" means anything another module or a user config depends on: a class or function
signature crossing a package boundary, a data model or schema, a config key, a CLI argument, a table
schema. When unsure which side of the line a change falls on, it needs a plan.

## Steps

### 1. Understand the request

What is being asked, who benefits, and **what does done look like as a pass/fail statement**. If
the request is vague, ask now — do not investigate code for a direction that may change.

For a bug, the cause must already be known: run the `lab-diagnose-bug` skill first. A plan built on a guessed cause plans the wrong change.

### 2. Investigate the current state

**Start with the `lab-knowledge-base` skill**, then [ARCHITECTURE.md](<project-root>/docs/ARCHITECTURE.md), 
then the code. That order is the whole point of the KB: it replaces a search pass.

Record what already exists and can be reused, what changes versus what is new, the patterns the
change must follow, and the constraints you discovered.

### 3. Clarify the unknowns

Resolve ambiguity before committing to a plan. When more than one approach is viable, **present
the options with their tradeoffs** one at a time using "askUser" or similar tool — do not pick silently. Name your assumptions explicitly.

### 4. Assess impact and risk

Which components the change touches, what could go wrong, and what must exist first. Tables in
[references/templates.md](references/templates.md).

Flag anything that breaks backward compatibility. **Never assume it is acceptable — ask.**

### 5. Write the acceptance criteria

Given/When/Then, every one of them pass/fail. Cover the happy path, the error cases, and the edge
cases. These become the failing tests in the implementation phase, so an AC that cannot be turned
into a test is not finished.

### 6. Break it into ordered tasks

Each task states *what* to build, the interface contract if it defines one, and which AC it
satisfies. Order by dependency; call out what must happen first.

### 7. Write the plan and stop

Write `backlog/YYYY-MM-DD-<kebab-case-slug>.md` using the custom template in `<project-root>/agent-instructions/PLAN_TEMPLATE.md`
if not available then use the default one [references/templates.md](<skill-dir>/references/templates.md), present a summary — scope, task count, top
risks, ACs — and include a clickable Markdown link to the plan file in the chat reply.
Ask explicitly: **"Ready to proceed?"**

**Do not start implementing until the answer is yes.** This is the gate; without it the rest of
this skill is decoration.

## Plan lifecycle

A plan is named `backlog/YYYY-MM-DD-<slug>.md`, dated the day it was written. The prefix keeps the
directory in chronological order and never collides between branches, which a running counter does.
It **moves to `backlog/done/` when implementation is complete as part of creating the MR.**
## Anti-patterns

- Planning without investigating first — the plan will duplicate something that exists.
- Acceptance criteria that cannot fail ("should be intuitive", "works well").
- One monolithic task instead of ordered pieces.
- Starting to code "while waiting for approval".
- Inventing requirements that were not asked for.
