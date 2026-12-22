# 0050 Published snapshot

- Status: Accepted
- Date: 2026-12-23

## Context

A record holds one data map and a published flag. An edit replaces the data, so a role that may
update but not publish changes the public content at once. Public reads, public lists and options
then show work that no one approved. Review of the code (2026-12-22) confirmed this.

Revisions already keep the data of each publication, and discard restores the last one. They are not a
safe source for the public content: revisions are pruned, and a pruned publication would leave no live
version to serve.

## Options considered

1. **Read the live version from the last publication revision.** No schema change. Breaks when pruning
   removes that revision, and every public read then searches the history.
2. **Keep a second table of published records.** Clean separation, but two writes per publish must
   stay consistent, and every list query joins two tables.
3. **Add a live-data column to the record row.** Publish copies the draft into the column in the same
   transaction; public reads read the column. One row, one transaction, no history dependency.

## Decision

Option 3. The record gains a `live` value: the data as it was at the last publish. Then:

- **Edit:** changes the draft only. Public reads and lists do not change.
- **Publish:** copies the draft into `live` and sets the published flag, in one transaction, under the
  write lock (ADR 0040 for the pinned revision that is added separately).
- **Unpublish:** clears `live` and the flag. The public sees nothing.
- **Public reads and lists:** read `live`. A record without `live` is not public.
- **Admin reads:** read the draft and show whether a live version exists.
- **Discard:** unchanged. It restores the draft from the last publication revision.
- **Delete:** removes the row, so the live value goes with it.
- **Hidden fields (ADR 0040):** the field projection applies to the live value as it does to the draft.

**Migration.** Existing databases get the column on start, added only when missing. Rows published
before the change are backfilled with their current data, because that data is what the public saw.
The backfill runs once, in the same start-up step.

## Consequences

- An editor can work on a draft without touching the public site. This is the behaviour the parity
  list had marked as done; it now holds.
- Publishing a record writes its data twice, once as draft and once as live. Records are small, so the
  cost is accepted.
- The storage contract gains a case in the shared contract tests (memory and SQLite): an edit after
  publish is invisible to the public until the next publish.
- Revision history stays as it is. It is not used for public reads.
