# 0039 Slug claims enforced by storage

- Status: Accepted
- Date: 2026-12-22

## Context

ADR 0038 checks slug uniqueness in the application before a write. Two writes that run at the same
time can both pass that check. Storage must refuse the second one.

## Options considered

1. Trust the application check. Races slip through.
2. A unique index on the slug column. Works for plain fields, but slugs live in JSON documents and
   locale overlays, so a column index does not fit.
3. A claims table in the storage layer, written in the same transaction as the record, with one row per
   claimed value and scope.

## Decision

Option 3.

- A `slug_claims` table holds one row per type, scope, locale, field, value and record. The scope is
  `record` for the record's own fields and `translation` for one locale's values, so the two do not clash.
- Each write that carries a slug replaces that record's claims and refuses the write if another record
  holds the same claim. The refusal is the same validation error as the application check.
- Trashing a record releases its record claims. Hard deletion releases all claims. A translation draft
  keeps its claim, so the record still holds its locale slugs.
- At startup the server scans every record once. Duplicates left by earlier races are logged and left
  unclaimed until an editor renames one.
- The application check stays. It gives the editor the message before the write starts; the claim is
  the backstop for races.

## Consequences

- Uniqueness holds under concurrent writes in every storage backend (ADR 0008 and later backends must
  serialise claim writes).
- The claims table is one more table to migrate and back up.
- Writes outside the claim path hold no claims until the next startup scan; the storage layer exposes one
  path for claim-carrying writes to keep that small.
