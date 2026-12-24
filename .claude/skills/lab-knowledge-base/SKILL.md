---
name: lab-knowledge-base
description: "Use at the START of every task, before discovery or questions, and whenever reading, ingesting, updating, correcting, or retiring knowledge. Also use after any change that alters documented behaviour or adds something worth documenting, and when the user hands over a document. Single entry point for documents (docs/documents/) and verified facts (docs/facts/)."
---

# Knowledge base

`docs/` is the central place where all of your verified hard knowledge lives. It contains both documents and verified facts.

- `docs/documents/` are structured files that contain detailed information on a specific topic.
- `docs/facts/` are individual pieces of information that have been confirmed to be accurate and reliable.

Detailed procedures live in `references/`. Load only the one you need, and read it before acting.

| Action | Reference to read first |
|---|---|
| Find an answer in a document corpus | `references/docs-reading.md` |
| Find a verified fact | `references/fact-reading.md` |
| Update, add, ingest, or retire a document | `references/docs-authoring.md` |
| Record, correct, or retire a verified fact | `references/fact-authoring.md` |

## Rules

1. Do not duplicate information. Always check existing documents and facts before adding new facts or documents.
2. If a fact or document exists, update it rather than create a new one.
3. Update ordinary docs automatically when a task makes them stale or incomplete. ADRs are the
   exception: use `lab-architecture-decision-records` and get explicit approval before creating,
   updating, or superseding an ADR.

## Read knowledge

1. Facts: read `references/fact-reading.md`. Read facts first; they are the cheapest source.
2. Documents: read `references/docs-reading.md`. Select the relevant corpus before descending.

## Write or update documents

1. Before finishing a task that changes behaviour, adds a feature, or makes a node false, update or add the affected docs using `references/docs-authoring.md`.
2. A document the user hands over on the spot is ingested with the same reference.

## Write or update facts

1. A costly new fact is discovered: record it using `references/fact-authoring.md`.
2. A fact is contradicted by a fresh source: trust the source, tell the user, and correct the fact using `references/fact-authoring.md`.
