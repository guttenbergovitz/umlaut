# 0041 List paging reports has_next

- Status: Accepted
- Date: 2026-12-22

## Context

Cursor-paged lists (ADR 0021) tell a client a cursor for the next page, but not whether one exists. A
client that wants a "next" button must request an empty page to find out.

## Options considered

1. A total count. Costs a second query on every list, and the count goes stale under writes.
2. Fetch one extra row and report whether it exists. One query, no count.
3. Leave the paging as it is and document the empty-page probe.

## Decision

Option 2. List responses add a boolean `has_next` beside `items` and `next_cursor`, and a `Link` header with `rel="next"` when a next page exists (ADR 0049). The handler fetches `limit + 1` rows, reports
whether the extra row exists, and returns at most `limit` items. The field is additive, so existing
clients keep working.

A total is not part of this decision. If a client needs page counts, that gets its own decision and its
own storage method.

## Consequences

- Clients can build "next page" controls without an extra request.
- The OpenAPI document and the TypeScript types gain the optional field and the header.
- The same field applies to the record list and the audit list; aligning their size limits is separate work.
