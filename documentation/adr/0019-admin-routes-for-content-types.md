# 0019 Admin routes for content types

- Status: Accepted
- Date: 2026-12-21

## Context

The admin panel serves pages for content types and records: a list, a new-record form and a
record form, each with a POST. Static assets live under `/admin/assets/`.

Go's `ServeMux` refuses to register two patterns that both match some path and neither of which
is more specific. `GET /admin/{type}/new` and `GET /admin/assets/` both match `/admin/assets/new`,
so registering both panics at start-up. A content type may be named `assets` or `new`, so the
clash cannot be fixed by reserving names alone.

## Decision

The admin mounts one catch-all for paths under `/admin/` after the fixed routes (assets, login,
logout, the root page). The catch-all splits the path by hand and sets the `type` and `id` path
values:

- `GET /admin/{type}` lists records.
- `GET` and `POST /admin/{type}/new` show and save a new record.
- `GET` and `POST /admin/{type}/{id}` show and save a record.

Every type route runs behind the session check. Anything else under `/admin/` is not found.

## Consequences

- Route ordering is in one function (`typeRoutes`), covered by the admin tests, not in `ServeMux`
  precedence rules.
- A content type named `assets`, `login` or `logout` is shadowed by the fixed routes and cannot be
  managed in the admin. Rejecting these names when the model loads is still open.
- Read-only viewers of a record see the same URL with fields read-only and no save button.
