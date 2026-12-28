# 0046 Scheduled publication and expiry

- Status: Superseded in part by 0073
- Date: 2026-12-22

## Context

Editors want content to go live at a set time and to come down at another. A scheduled change must
publish exactly what the editor reviewed, not whatever the draft holds at that time.

## Options considered

1. A cron job outside the server. Another process to run, and it cannot see the editor's review.
2. Publishing whatever the draft holds at the set time. Publishes unreviewed edits.
3. A schedule that pins the reviewed revision, stored on the record, and a worker inside the server that
   applies it.

## Decision

Option 3.

- A publication and an expiry deadline are stored as UTC times on the record, with the pinned revision
  and a schedule version. Scheduling pins the current saved draft. Later edits leave the pinned snapshot
  and the schedule as they are.
- Publish now and Unpublish cancel both deadlines. Changing or cancelling a schedule checks the version the
  editor saw.
- The server checks for due work at startup and every five seconds. A due change is applied in one
  transaction that moves the public pointer, clears the deadline and advances the schedule version.
- If both deadlines passed during downtime, the expiry wins and the expired snapshot is never shown.
- A publication blocked by validation or references records a failure for the editor to review. Transient
  storage failures are retried.
- Editors enter and read dates in UTC.

## Consequences

- A scheduled publication is exactly the reviewed revision, so reviews stay meaningful.
- Publication can lag the deadline by up to one polling interval.
- The schedule is a record field, so it appears in revisions and in the audit log.
