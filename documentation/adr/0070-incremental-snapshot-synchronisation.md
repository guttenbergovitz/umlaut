# ADR 0070: Incremental snapshot synchronisation

- **Status:** Accepted
- **Date:** 2026-12-28

This proposal amends how ADR 0050's public copy is written to a sink. It takes effect only
when the owner changes the status to `Accepted` (decision gate `umlaut-6ow`; implementation
task `umlaut-ic8.3`). Evidence is in
`documentation/research/0002-architecture-and-roadmap-review-2026-12-28.md`.

## Context

`content.Service.Publish`, `Unpublish`, `Trash` and `Delete` call `syncPublic` while holding
the service write lock. On DynamoDB that lock is one leased item for the whole installation
(ADR 0054): the lease lasts one minute without renewal, writers that cannot get it receive 409,
and the Lambda function timeout is 30 seconds.

`syncPublic` loads every record of the type via `repo.List` (decoding drafts as well as live
records) and calls `Publisher.Sync`, which:

- writes every live record's `.json` and `.md` plus every non-default locale variant,
- lists all S3 objects under `<type>/` to find deletions,
- rewrites `manifest.json` and `llms.txt`.

Publishing a one-line edit in a collection of 500 pages with 3 locales therefore issues
thousands of S3 requests synchronously inside the global write lock. On Lambda, exceeding 30
seconds kills the instance mid-sync: the database already committed, part of S3 has new objects
and part has old ones, and other editors are blocked until the lease expires. `ErrPublicCopy`
then tells the editor to publish again, although the publication itself already succeeded.

## Options considered

### Option A: Synchronous incremental delta after releasing the write lock

Change the publisher port to apply a delta (upsert changed record(s) and locale objects,
delete unpublished keys, update the type index and manifest). DB commit finishes under the
lock; S3 I/O runs after `unlock()` for only the affected record. Reconcile writes go through a
per-record monotonic publish version so an older slow sync cannot overwrite a newer one.

- Benefits:
  - No new AWS service; works identically on local SQLite (DirSink) and S3; publish latency
    drops from O(N) to O(1) per-record operations.
  - Small blast radius on local development and tests.
- Costs and risks:
  - Concurrent publishes of *different* records of the same type race on `<type>/index.json`
    and `manifest.json` unless type index/manifest updates are serialised or retried on version
    conflict (S3 conditional `PutObject` with `If-Match`/`ETag` or a short per-type write lock).
  - Still runs inside the editor request's timeout budget on Lambda; a transient S3 outage
    still needs durable retry so a crash after DB commit cannot leave public copy stale
    forever without manual action.

### Option B: Durable dirty marker + queued worker sync (SQS) with delta application

Mark affected records/types dirty in the same DynamoDB write transaction as the state change,
publish a small event to SQS, and let a worker Lambda (same binary, worker mode) apply
coalesced per-type deltas with automatic retries. Local SQLite uses a post-commit synchronous
delta outside the lock so local behaviour stays immediate without extra processes.

- Benefits:
  - Editor HTTP request does no bulk S3 I/O; transient S3 errors retry automatically; worker
    concurrency can be serialised per type or deduplicated per record safely.
- Costs and risks:
  - Adds an SQS queue, worker Lambda configuration (or Lambda self-invocation) and IAM wiring
    to CloudFormation before the first real AWS deployment is verified.
  - Dirty-flag comparison is still needed so a sync finishing after a newer publish does not
    clear a newer dirty state; local and AWS execution paths diverge in timing (eventual
    consistency of a few seconds on AWS).

### Option C: Keep full-type synchronous `Sync` under the lock

- Benefits: no interface or IaC change.
- Costs and risks: keeps O(N) S3 fan-out inside a 30-second Lambda timeout under a 60-second
  non-renewable global lease; does not scale to "many landing pages".

## Decision

Proposed: **Option A as the core mechanism, with a durable reconcile loop to recover failures
(Option B's SQS queue deferred unless real measurements show sync time exceeding the publish
budget).**

1. Introduce an incremental publisher port alongside (or replacing) `Publisher.Sync` so the
   domain computes the affected record(s) and deleted IDs and the snapshot package writes only
   those objects, the affected type index and the manifest. `SyncPublic` remains only as an
   explicit full reconciliation command, never per publish.
2. S3 I/O runs **outside** the cross-instance content write lock. Each published record and
   type index carries a monotonic version (publication timestamp/revision sequence or dirty
   generation) so out-of-order completions cannot roll a newer public copy back to an older
   one, and type index/manifest updates retry on conflict rather than writing blind overwrites.
3. Persist a `public_dirty` / pending-sync marker (or a dirty set keyed by type and record ID)
   in the same repository transaction as publish/unpublish/trash/delete. The marker is cleared
   only after the corresponding public version is confirmed written to S3. Failed syncs stay
   dirty and are retried on a subsequent publish, on an explicit reconcile command (ADR 0071),
   and (on AWS) by a lightweight periodic EventBridge trigger to a worker/reconcile invocation
   rather than an unbounded loop inside the HTTP process.
4. Editor API responses distinguish `published: true` (committed in the store) from public
   snapshot delivery state (`public_copy_pending` / last sync time) instead of returning an
   error that implies the database publish failed. Unpublish/delete report clearly that public
   removal is pending until the object deletion is confirmed (important for unpublish SLAs; if
   unpublish must be strongly immediate on S3, the delete of `<id>.json` and `.md` for that one
   key can still happen inline after commit because it is O(1)).

## Consequences

- The `content.Publisher` interface changes (or gains a delta method); `snapshot.Publisher`
  gains O(1) delta methods and an index-update strategy that tolerates concurrent type updates.
- Snapshot JSON/index format itself stays compatible (no consumer breakage); only the write
  pattern and internal dirty-state bookkeeping change. No new storage engine (ADR 0053 stands).
- Acceptance criteria for `umlaut-ic8.3` include a scale test/benchmark (e.g. 500 records,
  3 locales) and a simulated S3 failure mid-sync proving dirty markers survive and reconcile
  converges public S3 to the database.
- Follow-up: `umlaut-ic8.3`, blocked by ADR acceptance `umlaut-6ow`.

## Implementation scope note (2026-12-28)

Accepted by the owner alongside ADR 0075 (`umlaut-hra`). Implementation decisions for `umlaut-ic8.3`:

- The incremental path is used by `Publish`, `Unpublish`, `Trash` and `Delete` whenever the configured
  publisher implements `content.DeltaPublisher` and the repository implements `content.PublicSyncRepository`
  (all three built-in repositories do). Non-delta publishers keep the previous full `Sync` behaviour.
  Full `Publisher.Sync` stays as the reconcile mechanism behind `Service.SyncPublic` and the explicit
  `Service.ReconcilePublic` entry point.
- Option A is implemented directly: S3 I/O runs after the content write lock is released, serialised
  per process by a dedicated sync mutex, with monotonic per-change versions (`UnixNano` clock, strictly
  increasing per service instance) and S3 conditional writes (`If-Match` / `If-None-Match` on ETag) plus
  a `snapshot-version` object metadata value so a slow older write cannot overwrite a newer one. Before deleting a key the writer checks its
  stored `snapshot-version` and skips deletion if a newer version exists, then calls `DeleteObject`
  without `If-Match` (S3 rejects `If-Match` on `DeleteObject` for non-versioned buckets with 501).
  A deleted key keeps no version, so after every delta the writer reads the record again (strongly
  consistent on DynamoDB) and re-applies when its public state moved. Known limit: a process killed
  between its write and this check can leave the older state until the next change of that record or a
  full `schema reconcile`.
- Type `index.json` and `manifest.json` updates use compare-and-swap retries on ETag instead of blind
  overwrites, and never call `ListObjectsV2`. Index membership reflects the applied delta; concurrent
  writers in different processes converge on retry, while per-record object versions prevent record
  rollback.
- SQS (Option B's queue) is deferred per this ADR's decision. Dirty/pending markers live in the
  repository (in the same transaction as the record write) and are retried on the next publish of any
  record of the same installation, on `SyncPublic` / `ReconcilePublic`, and on every scheduled
  run (the ADR 0073 `rate(1 minute)` worker, the local 5 s loop and `umlaut worker schedules`). Local development and single-instance `serve` need no extra
  infrastructure.
- Hard `Delete` removes `<id>.json`, `<id>.md` and locale variants inline after commit (O(1)); if that
  removal fails, a durable tombstone sync job remains for retry.
