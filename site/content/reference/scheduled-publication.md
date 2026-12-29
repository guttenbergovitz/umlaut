---
title: "Scheduled publication"
description: "Pinned-revision scheduled publication and expiry: API, approval rules, retries and AWS/local triggers."
weight: 80
---

<!-- Copied from documentation/reference/scheduled-publication.md by task docs:generate. Edit the source instead. -->

An editor can write a draft now and schedule it to go live at a specific UTC time, optionally with an
expiry time when it goes back offline (ADR 0046 domain rules, ADR 0073 execution). What gets published is
**the exact draft revision that was pinned when the schedule was saved** — later edits to the draft never
change what goes out.

## Core rules

- **Pinned revision.** Scheduling saves `pinned_revision` (the draft revision number at schedule time)
  and a `schedule_version` (a small integer counter per schedule: 1, 2, 3…, incremented on every change,
  cancellation or execution). Both `pinned_revision` and the schedule snapshot are stored on the record
  and in every revision, and schedule actions are written to the audit log.
- **UTC everywhere.** `publish_at` and `expire_at` are stored and returned in UTC. In API JSON and in the
  panel use RFC 3339 with `Z`, for example `2026-12-29T09:00:00Z`.
- **Later draft edits stay draft.** When a scheduled publish runs, it copies the pinned revision's `data`
  and translations into the record's public `live` copy and updates publish timestamps, but leaves a
  newer draft in `data` untouched. REST reads for editors see the newer draft in `data` and the pinned
  content in public responses; visitors see only the pinned content.
- **Publish now and Unpublish cancel deadlines.** Manual `Publish` or `Unpublish` clears both pending
  deadlines in the same transaction. Moving a record to Trash or deleting it also removes it from the
  schedule due index so a deleted or trashed item can never publish by itself.
- **Expiry wins after downtime.** If both `publish_at` and `expire_at` pass while no worker ran (for
  example a weekend outage), the expiry wins: the pinned version is never shown and the record is
  unpublished with deadlines cleared.
- **Approval cannot be bypassed (ADR 0067).** On collections with `workflow: approval`, a `publish_at`
  deadline can only be set for a draft that is currently approved. At execution time the pinned content's
  review digest is checked again: if approval was invalidated or the pinned content no longer passes
  model validation and relation/media reference checks, it is **not** published. Instead `schedule.failure`
  is set for the editor to review and the pending deadlines on that schedule are cleared.
- **Transient errors retry; domain failures do not loop.** If the database/storage or reference lookup
  fails transiently, the deadline stays in the due index and the next run retries it. Overlapping worker
  runs are guarded by an atomic compare-and-swap on `schedule_version` inside the repository transaction,
  so two workers can never publish the same schedule version twice.
- **Same public outputs and webhooks as manual publish.** Executing a scheduled publish or expiry uses
  the exact same post-commit seam outside the content write lock as manual publish/unpublish: incremental
  snapshot delta updates (ADR 0070) and `record.published` / `record.unpublished` change webhooks
  (ADR 0074). Merely scheduling or rescheduling a draft changes no public files and sends **no** webhook.

## REST API

Both actions require the caller's **publish** permission on the collection.

### `PUT /api/v1/{type}/{id}/schedule`

Sets or replaces the schedule:

```json
{
  "publish_at": "2026-12-29T09:00:00Z",
  "expire_at": "2026-12-31T17:00:00Z",
  "schedule_version": 0
}
```

- Send at least one of `publish_at` or `expire_at` non-null; `null` for one field leaves only the other
  deadline active. All dates are UTC RFC 3339.
- `schedule_version` is optional in the body; when present (or via `?schedule_version=` on DELETE), it
  must equal the current `schedule_version` or the server responds **412**
  `urn:umlaut:problem:precondition-failed` and changes nothing. You can also pass `If-Match` with the
  record's draft ETag to refuse scheduling if the draft changed since you read it.
- On `workflow: approval` collections an unapproved `publish_at` returns **409** (`conflict`).
- Response **200** returns the `Record` envelope with a `schedule` object when deadlines or a failure
  remain:

```json
{
  "id": "…", "type": "articles", "published": false,
  "data": {"title": "…"},
  "schedule": {
    "publish_at": "2026-12-29T09:00:00Z",
    "expire_at": null,
    "pinned_revision": 3,
    "schedule_version": 1
  }
}
```

### `DELETE /api/v1/{type}/{id}/schedule`

Cancels pending deadlines (`?schedule_version=` optional version check; `If-Match` optional draft check).
Returns **200** with the record (and no `schedule` key once no deadlines or failure remain).

## Admin panel

Each record's editor page has a **Schedule** link under *More about this record* (or open
`/admin/{type}/{id}/schedule` directly). The page shows current deadlines in UTC, the pinned draft
revision and schedule version, a review alert if a previous scheduled run failed, and a form to save or
cancel deadlines in UTC.

## When runs happen (AWS vs local)

- **On AWS Lambda:** one EventBridge rule with `rate(1 minute)` invokes the non-HTTP `WorkerFunction` with
  `{"task":"schedules"}`. A run therefore happens **within one minute of the scheduled time** (plus batch
  time), not on a 5-second timer — Lambda execution environments freeze between invocations, so an
  in-process timer would not fire reliably. The worker queries only the shared schedule table's due
  partition for `due_at <= now` (a single DynamoDB `Query` — never a `Scan`, no per-collection GSI needed)
  in batches of up to 50 items. Overdue items left over from downtime are picked up by the next run.
- **Local `umlaut serve` (SQLite or memory, not on Lambda):** a single-process runner checks due work once
  at start-up and then every **5 seconds**, draining and stopping cleanly when the server shuts down.
- **Every run also retries pending public copies** whose earlier snapshot write failed (ADR 0070).
- **Explicit CLI run (cron, CI, maintenance or non-HTTP invocation):**

```sh
umlaut worker schedules --schema path/to/content-types.yaml --db path/to/umlaut.db \
  [--snapshot-dir DIR | --snapshot-s3 BUCKET] [--webhooks webhooks.yaml]

# Against DynamoDB:
umlaut worker schedules --schema path/to/content-types.yaml --dynamodb-prefix umlaut \
  --snapshot-s3 MY_PUBLIC_SNAPSHOT_BUCKET --webhooks webhooks.yaml
```

The command opens the store without binding any HTTP port, runs one bounded batch (default 50, `--limit`
to override), prints `applied N due schedules` and exits. Transient errors return a non-zero exit status
so a cron or CI job can alert.

## Due index design (no Scan, ADR 0052 / ADR 0073)

Repositories update the due index in the **same transaction** as the record write (`schedules` SQLite
table with an index on `due_at` and `<prefix>_schedules` DynamoDB table with `pk = "schedule"` and sort
key `<19-digit UnixNano>#<type>#<id>`). When both deadlines exist, the index key uses the earlier of the
two, so an expiry is never missed behind a later publish deadline.
