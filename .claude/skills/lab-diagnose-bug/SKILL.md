---
name: lab-diagnose-bug
description: "Use when a defect is reported — a failing job, wrong data, an exception, a flaky test — and before any attempt to fix it. Reproduces the bug, traces it to its exact cause, and states the confidence and blast radius. Diagnosis only: it does not change code."
---

# Diagnose a bug

**Diagnosis only — this skill does not edit code, branch, or fix.** It ends with a cause and a
confidence level, which is what the fix is then built on.

Two rules carry this whole skill, and both are broken under pressure:

> **Do not fix a bug you cannot observe.** A fix for an unreproduced defect is a guess that ships.
>
> **Fix the cause, not the symptom.** A patch at the place the exception surfaced usually moves the
> failure rather than removing it.

## 1. Intake

Collect what makes this defect concrete: expected versus actual behaviour, the exact error and
stack trace, the pipeline config that triggered it, the environment (local or cluster), and how
often it happens.

**Check the knowledge base first** with the `lab-knowledge-base` skill — search
by the symptom string. A known gotcha here ends the diagnosis in one file read.

## 2. Reproduce — cheapest level that still shows the bug

Work down this ladder and stop at the first level that reproduces:

| Level | How | Cost |
|---|---|---|
| **Component** | a test at the boundary of the suspect component, with fakes for its collaborators and the smallest input that triggers it | minutes |
| **Local** | the application run locally over a small dataset or a local stand-in of its dependencies | tens of minutes |
| **Real environment** | a real run with the real config and real data | expensive — needs the user |

A component-level reproduction is worth more than a cluster one even when both work: it is the
thing you will keep as the regression test.

**Record the exact conditions**: config keys and values, runtime and dependency versions, data
shape. A reproduction nobody else can repeat is not a reproduction.

## 3. The verdict gate — required

State one of three, explicitly, before going further:

- **CONFIRMED** — observed at least once, repeatable, failure captured, conditions written down.
  → continue to step 4.
- **PARTIAL** — reproducible but inconsistent. Give the rate (for example 3/10) and what varies
  between the runs that fail and those that do not. → continue, and flag the intermittency: an
  intermittent bug is usually concurrency, ordering or resource, and that narrows step 5.
- **CANNOT REPRODUCE** — say what you tried at each level and **what you need** to get further: a
  config, a data sample, a log, a cluster run. → **stop here and ask.** Do not proceed to a fix.

Guessing past this gate is how a patch gets written for a defect that was never understood.

## 4. Trace, do not guess

Locate the entry point (grep the error message, the failing class, the config key), then follow the
call chain to the failure point, reading each step. Ask at the failure point: **which assumption is
violated, and by what input?** Check whether the bug is here or in something this code calls.

`git log` and `git blame` on the file often name the change that introduced it.

## 5. Classify the cause and state your confidence

| Category | Looks like |
|---|---|
| **Logic** | wrong condition, missing branch, off-by-one |
| **Data** | unexpected null, type mismatch, encoding, an assumption about the source schema |
| **Concurrency / ordering** | partition-dependent results, race on a shared resource |
| **Configuration** | wrong default, a missing or misspelled option, an option that silently does nothing |
| **Integration** | driver or engine behaviour differing from the documented one, upstream contract change |
| **Resource** | memory, connection pool, file handles |

Then state confidence — and state it honestly:

- **Confirmed** — you can point at the line and explain the mechanism.
- **Likely** — the evidence fits and nothing contradicts it.
- **Suspected** — it is the best hypothesis you have.

Naming the level is what stops "I think it is this" from silently becoming "it is this".

## 6. Blast radius

What else calls the faulty code, what a fix could break, and whether tests currently cover it. This
is what decides whether the fix needs a plan or is a one-file change.

## 7. Report and hand over

```
Cause: <path/to/file:line> in <function> — <the mechanism, one sentence>
Category: <logic | data | concurrency | configuration | integration | resource>
Confidence: <confirmed | likely | suspected>
Reproduced at: <component | local | real environment> — <conditions>
Blast radius: <who else calls it, what could break, current test coverage>
Fix direction: <the direction, not the patch>
```

Then:

- **Non-trivial fix** (more than one file, a public contract, a schema) ->
  `lab-plan-change` skill
- **Otherwise** → `lab-implement-change` skill, where the reproduction from
  step 2 becomes the failing regression test.

## This skill does not

Edit source, create branches or MRs, or decide the fix. It produces the cause; the decision of what
to do about it belongs to the next phase.
