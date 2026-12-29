---
title: "API"
description: "Read and write records over the versioned REST API: envelopes, ETags, access patterns and errors."
weight: 60
aliases:
  - "/guide/api/"
---

The REST API lives under `/api/v1` and is contract-tested against [`contracts/openapi.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/contracts/openapi.yaml) (OpenAPI 3.1, JSON Schema 2020-12).

- For the **complete list of every route** (records, lifecycle, translations, preview, forms, sessions, tokens, users, roles and audit) see the generated [API endpoints reference](../../reference/api-endpoints/).
- For error envelopes and URNs see [API errors](../../reference/api-errors/).

## Authentication

- **Public reads** of published records (`GET /api/v1/{type}`, `GET /api/v1/{type}/{id}`, `GET /api/v1/{type}/by-slug/{slug}`, `GET /api/v1/{type}/singleton`, `GET /api/v1/{type}/options`) need **no token** and return only the last published `live` copy with hidden role fields removed. Unpublished or trashed records answer `404` to anonymous callers.
- **Writes and draft reads** need `Authorization: Bearer <token>` — either `UMLAUT_ADMIN_TOKEN` (static full-access token; unset disables static-token REST writes) or a personal API token issued from the **Account** page / `POST /api/v1/auth/token`, which acts within its user's role and permissions.
- **Hidden fields** are omitted from record responses (reads, writes, publish, restore and revision lists) according to the caller's field rules. Role-protected fields cannot be overwritten by `PUT`: their stored values are kept.
- **Browser sessions:** `POST /api/v1/admin/session` with login and password returns a CSRF token and sets an HttpOnly cookie; mutating session calls send `X-CSRF-Token`. The admin panel uses this session path (it does not use `UMLAUT_ADMIN_TOKEN`).
- **Token rate limit:** repeated wrong bearer tokens from one client address yield `429` with `Retry-After`. Sign-in and form submissions have their own limits.

## Record envelope and writes

A record JSON response looks like (verified against a running server):

```json
{
  "id": "bb965d4148a4b83331098377ca865eb5",
  "type": "articles",
  "published": false,
  "data": { "title": "Hello", "stars": 3 }
}
```

**Request bodies for `POST` and `PUT` contain the fields directly at the top level — do not wrap them in `"data"`:**
`POST /api/v1/articles` with body `{"title":"Hello"}` creates `{"id":…,"type":"articles","published":false,"data":{"title":"Hello"}}` (defaults such as `stars` applied when omitted).

When a snapshot sink is configured and incremental delivery (`ADR 0070`) cannot reach the sink after the database commit, `POST .../publish` (and `unpublish` / `trash`) still returns `200` with the committed `published` state and an extra `"public_copy_pending": true` field on the record envelope. The field is omitted once public delivery is confirmed; retry happens automatically on later publishes or reconciliation.

- **`POST /api/v1/{type}`** creates a draft and answers `201` with the record JSON and an `ETag` header. It does **not** currently set a `Location` header.
- **`PATCH /api/v1/{type}/{id}` (recommended)** applies a **JSON Merge Patch** (RFC 7396) with `Content-Type: application/merge-patch+json`: omitted fields are kept, `null` removes a field, nested objects merge recursively, and arrays (including page `blocks` lists) replace the whole array. Protected (`read-only`/`hidden`) fields cannot be changed. Send `If-Match` to pin the draft you read. Merging happens under the service write lock, so two concurrent patches to different fields do not overwrite each other.
- **`PUT /api/v1/{type}/{id}` is deprecated** in v1: it still **replaces the draft field map in full** (omitted fields are dropped unless protected by role rules), answers with the RFC 9745 `Deprecation` header, and will be removed in `/api/v2` after the ADR 0022 window (at least 6 months from the release that first deprecates it; no fixed `Sunset` date is set yet).
- **`DELETE /api/v1/{type}/{id}`** moves the record to the trash and answers `204`, or `409` when another record refers to it. The record leaves the public site at once, and every other route that names it answers `404`. A singleton has no trash: `DELETE` removes it for good.

## Trash

| Call | Result |
| --- | --- |
| `GET /api/v1/{type}/trash` | the trashed records of a type, each with `deleted_at`; paged with `limit` and `cursor` |
| `POST /api/v1/{type}/{id}/restore` | the record as a draft; `400` when another record has taken its slug |
| `POST /api/v1/{type}/{id}/purge` | `204`; the record, its revisions and the files of a media record are gone for good |

**To erase data for good, call `DELETE` and then `purge`.** Up to v0.54.0 `DELETE` alone did that.

All of these need the delete right, and the list also needs the read right. Purging a record that is not in the trash is `409`. A trashed record still counts as using the records it refers to, because it can be restored; purge it first when you want to remove both.

## Scheduled publication and expiry (ADR 0073)

Set UTC deadlines with `PUT /api/v1/{type}/{id}/schedule` (`{"publish_at":"2026-12-29T09:00:00Z","expire_at":null,"schedule_version":1}`) and cancel with `DELETE /api/v1/{type}/{id}/schedule?schedule_version=1` (both require publish permission). Scheduling pins the current saved draft revision (`pinned_revision` in the record's optional `schedule` object) — later draft edits do not change what publishes, and at run time only the pinned content is copied into `live` while a newer draft stays unpublished in `data`. Changing or cancelling with a stale `schedule_version` answers `412 precondition-failed`; scheduling an unapproved draft on an `approval` workflow answers `409`. Expiry wins when both deadlines pass while workers were down. Scheduled runs emit the same snapshot updates and webhooks as manual publish. Timing: within **1 minute** on AWS (EventBridge cron) and within **5 seconds** on local `serve`. Full reference: [Scheduled publication](../../reference/scheduled-publication/).

## Versions and optimistic concurrency (`ETag` / `If-Match`)

Every record response, except a lookup by slug, carries an HTTP `ETag` header such as `"3"` — the current draft revision sequence number (the number is in the HTTP header, not a JSON field). Send that value back in `If-Match` on `PATCH`, `PUT`, publish, unpublish, discard, restore or translation writes to pin the draft you read:

- If the draft is still at that revision, the write proceeds under the write lock and the response carries a new `ETag`.
- If someone else saved in the meantime, the server answers **HTTP `412` with `type: "urn:umlaut:problem:precondition-failed"` and nothing changed**. Without `If-Match` a write applies to the current draft unconditionally.

## Lists, access patterns and paging

- A list reads through a declared `pattern` (`GET /api/v1/articles?pattern=by_status&status=draft`). Every collection has the implicit pattern `all` (ordered by ID).
- A list without `pattern` (when the caller omits it and no default is implied), an undeclared pattern, a parameter not named by the pattern, or free `sort`, `filter[…]` or `q` query parameters are refused with `400` — pass `pattern=all` or a declared pattern explicitly. The public API has **no text search** (`parity` ADR 0052; title search exists in the browser panel and relation pickers, done client-side from option labels/IDs — ADR 0063).
- Lists are cursor-paged with `limit` and `cursor` query parameters (after `pattern=`). Default page size is 20, max 100 (bounded per collection by `list` in the model). Follow the returned cursor while the response reports another page (`has_next`, ADR 0041; check `contracts/openapi.yaml` for exact response property names).
- `GET /api/v1/{type}/by-slug/{slug}` finds one published record by its slug: the field named `slug`, or else the first `slug` field of the type. Every caller gets the published version, and the response has no `ETag`; read the record by its `id` before you edit it. After a slug change the old slug works until the record is published again.
- Add `?locale=pl` on single-record reads to get a translation with fallback (`Content-Language` response header names the language actually served). A `?locale=` list omits records unavailable in that language, so a page can have fewer items than `limit` — page with the cursor until the end if you need all of them.

## Other resource groups

- **Translations:** `GET` and `PUT` `/api/v1/{type}/{id}/translations/{locale}` read/write draft overlays; publishing the record publishes all locales together. `mode: document` cannot be written yet.
- **Preview:** `POST /api/v1/{type}/{id}/preview-token` mints a one-hour signed token (requires read rights and `UMLAUT_PREVIEW_SECRET`); `GET /api/v1/{type}/{id}/preview?token=…` reads the draft with only that token (no login) as public readers see it. See [Build a site with umlaut](../building-a-site/).
- **Users, roles, tokens and audit:** paths under `/api/v1/users`, `/api/v1/roles`, `/api/v1/tokens` and `/api/v1/audit` (audit requires `users.manage` permission). Exact bodies are in `contracts/openapi.yaml`.
- **Public forms:** `GET /api/v1/forms/{key}` and `POST /api/v1/forms/{key}/submissions` — served only when forms are configured; see [Forms](../forms/).

## Conventions

- Timestamps are RFC 3339 in UTC. IDs are generated hex strings.
- Error responses use RFC 9457 `application/problem+json`; field validation errors include `errors` entries `{field, message}` (see [API errors](../../reference/api-errors/)).
- The version is in the path (`/api/v1`). Breaking changes require a new version; deprecations are announced before removal (ADR 0022, response headers signal deprecated routes where configured).
