# ADR 0078: REST DELETE moves a record to the trash

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

The same word does two things (`umlaut-9bj`). In the panel, removing a record moves it to the trash, where it can
be restored or purged. `DELETE /api/v1/{type}/{id}` removes the record and its revisions for good. The API has no
route to list the trash, restore a record or purge it.

So one wrong call from a script destroys content that the panel would have kept. A script also cannot undo what an
editor did in the panel.

Two smaller differences come with it:

- A signed-in reader who asks for a trashed record by ID gets it, with nothing that says it is in the trash.
- Purging a media record in the panel also removes its cached image variants. `DELETE` leaves them.

ADR 0022 calls a change like this breaking, but allows it in a minor release before v1.0.0 when the release notes
say so.

## Options considered

### Option A: `DELETE` moves to the trash, and purging is its own route

- Benefits: the API and the panel mean the same thing. No single call destroys content.
- Costs and risks: an existing caller still gets `204`, but the data stays. A script that must erase data, for
  example at a person's request, silently stops doing so until it also calls purge.

### Option B: `DELETE` stays permanent, and the API gains routes for the trash

- Benefits: nothing changes for existing callers.
- Costs and risks: the shortest and best-known call stays the dangerous one, and the two meanings remain.

### Option C: only document the difference

- Benefits: no code. The guides already carry the warning.
- Costs and risks: scripts still cannot restore anything, and the warning helps only those who read it.

## Decision

Option A. umlaut is before v1.0.0, so this is the cheapest time to make the change.

| Route | What it does |
|---|---|
| `DELETE /api/v1/{type}/{id}` | Moves the record to the trash. `204`, as today. |
| `GET /api/v1/{type}/trash` | Lists trashed records by ID, with `limit` and `cursor`. Each has `deleted_at`. |
| `POST /api/v1/{type}/{id}/restore` | Restores the record as a draft. `200` with the record. |
| `POST /api/v1/{type}/{id}/purge` | Removes a trashed record and its revisions for good. `204`. |

- **Rights.** All four need the delete right, as in the panel. With the own scope they cover only the caller's own
  records. Hidden fields are left out of the list and of the restored record.
- **Purge needs the trash first.** Purging a record that is not in the trash is `409`. Erasing data therefore takes
  two calls. Purging a media record also removes its cached variants.
- **References.** A record in use cannot be trashed or purged: `409`, naming the first use, as today.
- **Restore.** If another record has taken the slug, the answer is `400` on the slug field and the record stays in
  the trash. A restored record is never published by itself.
- **Singletons** have no trash. `DELETE` still removes one for good, as **Delete** does in the panel.
- **A trashed record is not found.** Every other route that names it by ID answers `404` to every caller, and a
  second `DELETE` does too.
- **Webhooks.** `DELETE` of a published record now sends `record.removed` with the reason `trashed` instead of
  `deleted`. Purging sends nothing, because the record was no longer public.

## Consequences

- The change is breaking. The release notes and the API guide say it first, with the two calls that replace the old
  one. No deprecation header is sent, because the route itself stays.
- The contract changes before the code, and `info.version` goes up.
- The trash list reads every record of the type, as the panel's Trash page does now. That is fine for small types;
  a large one would need its own index.
- More records stay in storage until someone purges them.

## Not included

- Removing trashed records after a set number of days. It stays a separate item in `parity.md`.
- Bulk restore and purge.
- Removing personal data from backups.

## Implementation note (2026-12-29)

- The trash list also needs the read right, because it shows record data. The panel's Trash page does the same.
- Purging a media record removes its original file as well as its cached variants, as the panel does.
- A trashed record still counts as using the records it refers to, as before, so that it can be restored whole.
  Those records can be trashed once it is purged.
