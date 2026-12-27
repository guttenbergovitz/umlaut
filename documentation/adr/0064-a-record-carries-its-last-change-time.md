# 0064 A record carries its last change time

- Status: Accepted
- Date: 2026-12-27

## Context

The dashboard should list what changed lately (`umlaut-tdt.37`). A record stores when it was first and last
published, but not when it was last saved. Revisions have that time and the author, but reading the history of every
record to find the newest costs far more than the list is worth.

The dashboard already reads every record of every type the viewer may read, to count them.

## Options considered

1. **A change time on the record**, set by every write. The dashboard sorts what it has already read. No new reads.
2. **A change log**: one more item per write, read newest first. Cheap to read and it keeps deletions, but it is a
   second thing every store must write in step with the record, and the access rules must be applied to it again.
3. **Read the revisions.** No schema change, one history read per record.

## Decision

Option 1.

- A record has `updated_at` and `updated_by`, set by the store on every write of the record, as revisions already
  are. `updated_by` is the name history shows.
- SQLite adds the two columns. Records not written since have no value and are not listed. Nothing is backfilled.
- The dashboard lists the ten latest changes across the types the viewer may read, within the viewer's scope, with
  hidden fields left out of titles. Records in the trash are not listed.
- The public API does not return the two fields. Adding them is a separate change to its contract.
- No declared access pattern and no DynamoDB index is added: the dashboard orders what it reads for its counts.

## Consequences

- The list costs no extra reads.
- The dashboard keeps reading every record. That cost is already there, is not measured on AWS (`umlaut-34n`), and
  would need its own answer, such as stored counts, for a large collection. A change log (option 2) would then be
  worth a second look.
- Deleted records do not appear among recent changes.
