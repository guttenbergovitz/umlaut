# ADR 0052: Declared access patterns and list limits

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

A list read today loads every record of the type and then filters, searches and sorts in memory
(`content.Service.ListPage` calls `Repository.List`, which returns the whole type). The code comment
says this is the proof-of-concept shortcut and must move into the repository when a backend needs it.
The API accepts `filter[field]` on any visible field and `sort` on any field, and the service also
has a free-text `Search`. None of this has an index behind it.

The AWS-first direction (ADR 0051) needs a data layer where every read has a cost that can be
bounded in advance. DynamoDB has no ad-hoc query: a read is a key lookup, a query on a declared index,
or a scan. A scan costs in proportion to the whole collection, so an unindexed filter is not just slow,
it is an open-ended bill. The same rule protects SQLite deployments: a list that scans the table grows
with the content.

## Options considered

1. **Generic query engine.** Any field can filter and sort; the backend creates indexes on demand.
   Matches what general CMSs offer, but cost and latency depend on data size and on whatever a caller
   asks for. Not bounded, and it needs a query planner per backend.
2. **Declared access patterns only.** Each content type lists the reads it supports: which fields
   filter by equality, which field sorts, and which fields a list row shows. A read that matches no
   declared pattern is refused. Every pattern maps to one index.
3. **No lists beyond lookup by ID and slug.** Smallest surface. Too limited for the listings that
   landing-page and brand sites need, such as latest items or items in a category.

## Decision

Option 2.

**Declaration.** A content type declares `access_patterns` in its YAML:

```yaml
articles:
  fields:
    category: {type: relation, target: categories}
    published_at: {type: datetime}
  access_patterns:
    - name: latest
      sort: published_at
      direction: desc
    - name: by_category
      equal: [category]
      sort: published_at
      direction: desc
  list:
    page_size: 20
    max_page_size: 100
    show: [title, slug, published_at]   # the fields a list row carries
```

The schema loader rejects a pattern whose fields do not exist or whose field type cannot be indexed
for equality or sort: equality works on every field type except textarea, group and blocks, and
sorting works on text, number, boolean, select, date, datetime and slug. A relation filters by its target
identifier but is not ordered. Every type also has the
implicit pattern `all`: its records in ID order. That order is the primary key, so listing with `all`
is a query on the key and needs no declared index. A type may not declare a pattern named `all`.

**Reads.** The list API takes a pattern by name, `GET /api/v1/{type}?pattern=by_category&category=<id>`.
A read that names no declared pattern is `400` with a problem response. There is no free `filter[field]`,
no `sort` on undeclared fields and no `search` in the list API. Lookup by ID and slug stays as it is.

**Limits.** Defaults are the starting values from the design review and must be measured before a
release. Per type: at most three patterns, and each one is one index. Per table: at most three secondary
indexes on the AWS backend. A record may hold at most 64 KiB of stored JSON, checked on write. A list row
carries only the `show` fields, targeted at 2 KiB. Pages hold 20 records by default and 100 at most.
Relations are expanded one level, at most 20 per request.

**Paging and totals.** Lists use cursors only; offset paging is refused. A list response reports
`has_next` (ADR 0041). Counts of the whole collection are not returned, because they cost a full read.

**Refusal, not fallback.** No backend answers an undeclared read with a scan or an in-memory filter.
Unindexed reads fail with a clear problem response. Tests check that the SQLite and in-memory
backends refuse them too, so behaviour matches across backends.

**Changing patterns.** Adding a pattern to a collection that already holds records needs a backfill
of its index. The schema gate (ADR 0010) reports it as an operation with an estimated cost and requires
an explicit start. Removing a pattern is a breaking change to the API contract.

**Breaking change.** The current list API accepts any field and any sort. umlaut is pre-1.0 and no
consumer depends on v1 yet, so the change is made now, in one release, with a changelog entry and an
updated OpenAPI contract. The default page size changes from 50 to 20 for the same reason.

**Scan.** A scan is never a read path of the application. The AWS backend's IAM policy denies `Scan`
for the application role, and the code has no call to it. Migrations and exports use a separate role,
as ADR 0051 says.

## Consequences

- The schema YAML gains `access_patterns` and `list` sections, and the loader checks them.
- Free-text search leaves the list API. ADR 0036 is superseded in part for that reason. Admin lookup by
  a label uses a declared pattern on the label field.
- Clients must name a pattern. Documentation and the OpenAPI contract list the patterns each type offers.
- Each backend implements the same patterns. The repository contract gains tests for declared reads,
  refused reads and cursor paging, run against memory, SQLite and, later, DynamoDB.
- The DynamoDB spike (`umlaut-34n`) now has a data model to implement: one key per record and one index
  per declared pattern, within the index limit.
- The limits are starting values. The DynamoDB spike measures read and write units against them, and
  the numbers may change before release.

## Implementation note

The SQLite backend answers a pattern read with one query on an expression index per declared pattern
(`umlaut_<type>_<pattern>`, over the equality fields, the sort field and the ID). The index is created at
start, after the model gate, and dropped when the model stops declaring the pattern. The memory repository
keeps the in-service match. Picker lookups use the same path, with the relation's own filter merged into the
pattern's equality fields; a relation filter that names a pattern field falls back to the in-service match.

## DynamoDB spike

`internal/store/dynamostore` stores records on DynamoDB: one table per collection, pay-per-request billing,
the base table keyed by a constant partition `r` and the record ID (so `all` is one query), and one global
secondary index per declared pattern (at most three, the ADR's limit): partition key the encoded equality
values (`*` when there are none), sort key the encoded sort value and the ID. Values are encoded so that
byte order is the service's order (nil, boolean, number, string), so a page is an exclusive start on the
sort key and nulls fall first ascending and last descending as they do on SQLite. Filters for the public
view and for own scope are filter expressions, and a read loops until it has its page.

The identity repository (`dynamostore/identity.go`) is on DynamoDB too: users and logins, tokens with digest
and per-user indexes, roles, grants and field rules, audit, sessions, second factor and recovery codes. It
passes the same contract suites as memory and SQLite (`contracttest`), on LocalStack.

Verified on LocalStack (`task dev:test-dynamo`): pattern walks, public walks, null order both ways, refusal of
a read no index serves, record round trip, not-found errors, slug claims, and the full identity contract.
Not verified: AWS itself, read and write units, and the eventual consistency of index reads, which LocalStack
does not reproduce.

Singletons and revisions are on DynamoDB too. Revisions are items in the collection's table; the sequence
counter is one item per record, advanced atomically; a record write and its revision are one transaction.
The shared content contract (`Run`, `RunSingleton`, `RunDelete`) passes on LocalStack. Pruning to the
retention bound runs after the write, so a failure there leaves one extra revision, never a lost one.

Decisions:

- Hot partition. Accepted. The base table keeps one partition `r` per type. Editorial write rates are
  human-paced, far below the ~1000 WCU/s per partition limit. Sharding the base table was rejected: it
  would make `all` a merge of ten keyset streams. Ceiling: revisit when a type sustains more than 100
  writes/s. Growth path: shard the index keys (not the base table) by a hash of the ID. Measure on AWS
  before deploy. GSI partitions have the same limit: an index on `status=published` is one hot partition.
- Index consistency. Accepted. Public pages do not read the database: they are static files on S3 and
  CloudFront, generated at publish time from the record. Admin pattern lists may lag by about a second
  after a write. The editor opens the record from the base table (strongly consistent); `all` reads the
  base table and is always current. Pattern lists may briefly miss a just-written record.
