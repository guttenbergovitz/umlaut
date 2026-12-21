# ADR 0011: Revision history, restore and discard

- **Status:** Accepted
- **Date:** 2026-12-21

## Context

Editing overwrites the record. Editors need to see earlier versions, return to one, and
drop unsaved changes. Without history, discarding a draft has nothing to return to.

## Decision

- A **revision** is an immutable copy of a record's data and published flag, with a
  sequence number (1, 2, ...) and a creation time. Every write appends one: create,
  update, publish and unpublish. The append happens in the same transaction as the change.
- **Restore** copies the data of a chosen revision into the current record and appends a
  new revision. History is never rewritten.
- A revision also records whether it is a **publication**: the write that made the record
  published (a publish, or an insert that is published). Editing a published record does
  not change that, so the publication revision keeps the data as it was published.
- **Discard** copies the data of the latest publication revision into the current record and
  appends a revision. A record that was never published has nothing to discard to: the
  request is refused with 409.
- **Retention:** at most 100 revisions per record. The oldest are removed first, but the
  latest published revision is never removed, so discard keeps working.
- Revisions are admin-only. Public reads never show them.

## Consequences

- Storage grows with edits, bounded by the retention limit.
- Every store implements the same revision contract (`contracttest`).
- Timestamps come from the store at write time; tests compare order and content, not times.
- Restore copies data without checking it against the current model. The schema gate
  (ADR 0010) refuses breaking changes unless accepted, so after an accepted breaking change an
  old revision can hold data the model no longer allows. Restoring such a revision stores it
  as it was. Validating on restore is a follow-up.
- The revisions table is new. A database created before this change must be recreated
  or migrated; no release has shipped with SQLite storage yet.
