---
name: lab-implement-change
description: "Use once an acceptance criterion is agreed — from an approved plan, a diagnosed bug, or a one-line statement for a small change — to build it. The TDD loop: failing test first, minimum code to pass, gates green. Hands over to lab-complete-a-task."
---

# Implement a change

Used by both paths: a planned feature and a diagnosed bug are built the same way.

## 1. Load what defines done

| Came from | Read |
|---|---|
| An approved plan | `backlog/<date>-<slug>.md` — acceptance criteria, task order, interface contracts, out of scope |
| A diagnosed bug | the root cause, its location, and the blast radius |
| A small change | the one-line pass/fail statement you agreed on |

Anything unclear gets asked **before** writing code.

## 2. Turn it into failing tests

One test per acceptance criterion, before the implementation. **Run them and watch them fail.**

A test that has never been seen red proves nothing — it may be asserting something that was already
true. For a bug, the failing test *is* the reproduction: if it passes before the fix, it does not
exercise the bug.

Follow the existing test layout and naming of the project (see [Coding Guidelines](<project-root>/agent-instructions/CODING_GUIDELINES.md) § Tests).

## 3. Implement the minimum that makes them pass

- Follow the patterns already in the codebase; read a similar component first.
- Match the interface contract from the plan exactly.
- Fix the root cause, not the symptom — and **only** the root cause.
- No scope creep beyond the acceptance criteria, and no refactoring of neighbouring code. A fix is
  not a cleanup.
- Do not optimise before it works.

If reality contradicts the plan — the contract cannot hold, an acceptance criterion turns out
untestable, the cause is not where the diagnosis said — **stop and say so.** Do not quietly
implement something else.

## 4. Run the gates

Run the lint, typecheck and full-test commands from [Coding Guidelines](<project-root>/agent-instructions/CODING_GUIDELINES.md)
§ Project Commands, then:

```bash
git --no-pager diff --stat
```

All green, and the diff stat matches what you said you would touch. A surprise in the diff is a
finding, not noise. The full bar is the Definition of Done in
[Coding Guidelines](<project-root>/agent-instructions/CODING_GUIDELINES.md).

## 6. Simplify

Ask the user if he wants to run a simplify pass of the implementation.

If it says so, load the `simplify` skill and execute it, if it's not available tell the user.

## 7. Hand over

Working code is not the end of the task. **Read the `lab-complete-a-task` skill now and run it** — do not stop here and do not wait
to be asked. It carries the change through documentation, commit and merge request.

That skill stops on its own.

## Anti-patterns

- Writing the implementation first and the tests after, shaped to fit what the code does.
- Reporting green without having run the full-test command.
- Widening the scope because "it was easy while I was in there".
- Fixing more than one unrelated defect in one change.
