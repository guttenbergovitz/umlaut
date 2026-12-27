# 0063 Finding records by title in the panel

- Status: Accepted
- Date: 2026-12-27

## Context

An editor cannot find a record by what it is called. The list filters only on declared fields, the command
palette takes an ID, and a picker matches names among the first 50 records. ADR 0052 removed free-text search
because a read must have a bounded cost, above all on DynamoDB, where every record read is billed.

## Options considered

1. **A `searchable` field with a prefix index.** Cheap to read, but it finds only the start of a title, costs
   a secondary index on AWS (at most three per type) and changes the model contract.
2. **A search service.** Full text, and another system to run and pay for.
3. **The browser filters a title list.** The panel fetches the IDs and titles of one type at once and searches
   them as the editor types. Substring match, no model change, the same on every backend. Each fetch reads the
   whole type, up to a limit.
4. **Title items in DynamoDB.** Option 3 read from small items written beside each record. Much cheaper to
   read; every write must keep them in step, and a change of `label` in the model rewrites them all.
5. **An embedded or in-memory cache.** Refused by ADR 0053: it is empty on a cold start and differs between
   instances.

## Decision

Option 3 now. Option 4 is the way out if measurements on AWS show the reads cost too much; it changes only
the DynamoDB adapter.

- One panel route returns the ID and title of the records of a type. The title is the record's label, as a
  picker shows it. The list's search box, pickers and the command palette use it.
- The route applies the viewer's access as any read does: read permission, own-records scope and hidden
  fields. Records in the trash are left out. It is not part of the public API.
- At most 5000 records of a type are read. Past that the panel says that it did not search everything.
- The browser keeps a fetched list for a short time and filters it itself, ignoring letter case and accents.
  No framework is added.

This is the one exception to ADR 0052's rule against reading a whole collection. Lists, filters and the
public API keep to declared access patterns.

## Consequences

- Editors find records by any part of their title, in all three places.
- A fetch of n records costs n records of read capacity. An estimate with 10 KB records is about 1,250 read
  units per 1,000 records; it has to be measured on AWS (`umlaut-34n`).
- DynamoDB returns at most 1 MB per request, so a large type needs many requests in turn. The limit bounds
  the wait as well as the bill.
- A newly saved record may be missing from search until the browser's copy expires.
- Text inside records is not searched.
