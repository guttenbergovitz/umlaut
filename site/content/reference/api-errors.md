---
title: "API errors"
description: "The RFC 9457 problem format of API errors, stable problem URNs and field validation errors."
weight: 20
---

Errors on the REST API and forms endpoints use [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem details with content type `application/problem+json` (ADR 0023).

## Envelope fields

A validation error from the core API looks like this:

```json
{
  "type": "urn:umlaut:problem:invalid-record",
  "title": "Invalid record",
  "status": 400,
  "detail": "invalid record",
  "errors": [
    { "field": "title", "message": "is required" }
  ],
  "error": "invalid record",
  "fields": [
    { "field": "title", "message": "is required" }
  ]
}
```

Fields present:

- `type` — stable URN string `urn:umlaut:problem:<slug>`. Match on `type` (and HTTP `status`), never on human-readable `title` or `detail`.
- `title` — short English summary.
- `status` — HTTP status code (also sent as the HTTP status).
- `detail` — human-readable explanation for this occurrence.
- `errors` — present on field validation failures (`400` with invalid fields): an array of `{field, message}` objects. On forms endpoints the key is also `errors`. (`field` is the field name; for a field inside a group or block, `field` is the top-level field name and `message` starts with a positional hint such as `item 2 field cover …` or `field heading …`.)
- **Legacy compatibility keys:** `error` (a string duplicate of `detail`) and `fields` (a duplicate of `errors`) are still written by the server during a migration window (ADR 0023) and may be absent in a future version. **New clients should read `detail` and `errors` and ignore `error` and `fields`.** Simple errors without field entries omit `errors`/`fields` and contain only the string keys.

Nested error paths note: clients mapping errors onto nested block form controls must currently use `field` plus the `message` hint; exposing a separate structured path field in the contract is an open follow-up task.

## Problem URNs and statuses

| HTTP status | `type` (`urn:umlaut:problem:…`) | When |
| --- | --- | --- |
| 400 | `invalid-request` | malformed JSON body, bad request parameter |
| 400 | `invalid-query` | bad list query: undeclared pattern, unknown filter/sort field or cursor |
| 400 | `invalid-record` | record or form submission fails schema validation (`errors` present) |
| 401 | `unauthorised` | missing, wrong or expired bearer token / unauthenticated draft read |
| 403 | `forbidden` | authenticated but lacking permission on the type, record or field |
| 404 | `not-found` | unknown record, unknown collection, unpublished/trashed draft read publicly, or disabled preview |
| 409 | `conflict` | state conflict: referenced-record delete blocker, singleton already exists, not approved for publish, no published revision to discard, write lock busy (`ErrBusy`) |
| 429 | `rate-limited` | sign-in or bearer token failure limit, or form submission limit exceeded (`Retry-After` header) |
| 500 | `internal-error` | unexpected server or storage failure |

### Special case: HTTP `412` (failed `If-Match` precondition)

A stale `If-Match` header (optimistic concurrency check, ADR 0040) is refused with **HTTP status `412`** and `Content-Type: application/problem+json`. However, there is currently a bug in the status-to-URN map: that response body carries `"status": 412` together with `"type": "urn:umlaut:problem:internal-error"` and `"title": "Internal error"`.

Until this is fixed, handle `412` by checking the HTTP status code (`response.status === 412`) and showing your concurrency UI ("someone else saved this record — reload or review changes"), rather than matching `type` for `internal-error`. This also applies if any other non-table status above (e.g. a 413/415 raised outside the forms handler) falls back to `internal-error`.
