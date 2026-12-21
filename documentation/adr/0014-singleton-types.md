# 0014 Singleton types

- Status: Accepted
- Date: 2026-12-21

## Context

Some content is one record per site, such as settings. A plain collection would allow many.

## Options considered

### Option A: a flag on the collection, enforced in storage

- Benefits: the rule is held where writes happen; two concurrent creates cannot both succeed.
- Costs and risks: each backend must implement the check inside its write transaction.

### Option B: a convention in the application

- Benefits: no storage work.
- Costs and risks: a race between two creates leaves two records.

## Decision

Option A. A collection marked `singleton: true` holds at most one record. The count and the insert
share one transaction (SQLite) or one lock (memory). A second create is 409. `GET
/api/v1/{type}/singleton` returns the record with the same visibility as a record read.

## Consequences

- Every new storage backend must implement `InsertSingleton` atomically.
- Reading a singleton that does not exist is 404, not an empty object.
