# REST API reference

The HTTP contract lives in `contracts/openapi.yaml` (OpenAPI 3.1). This page states the rules
that the contract follows. The decisions are in ADR 0021 (standards), ADR 0022 (versioning and
deprecation) and ADR 0023 (errors).

## Version

All routes are under `/api/v1`. A breaking change starts `/api/v2`, and the old version stays
for at least six months after the first release that deprecates it (ADR 0022).

Inside `v1`, new endpoints, optional request fields, response fields and enum values are added
without a new major version. Clients must ignore unknown fields.

## Standards

| Area | Rule | Status |
|---|---|---|
| Contract | OpenAPI 3.1 in `contracts/openapi.yaml`, written before the code | In place |
| Schemas | JSON Schema 2020-12 inside the OpenAPI document | In place (content-type export: planned) |
| HTTP | RFC 9110 verbs and status codes | In place |
| Timestamps | RFC 3339, UTC | In place |
| Lists | Cursor paging, `next_cursor` empty on the last page | In place |
| Errors | RFC 9457 `application/problem+json` | In place (ADR 0023) |
| Contract tests | Every route checked against `contracts/openapi.yaml` (kin-openapi), with and without a token | In place |
| Deprecation | `Deprecation` and `Sunset` headers | Built; no route deprecated yet (ADR 0022) |

JSON:API is not used (ADR 0021).

## Errors

Target shape, from ADR 0023:

```json
{
  "type": "urn:umlaut:problem:invalid-record",
  "title": "Invalid record",
  "status": 400,
  "detail": "invalid record",
  "errors": [{ "field": "title", "message": "is required" }]
}
```

Content type: `application/problem+json`. Validation failures stay `400` in v1, not `422`
(ADR 0021). During the migration window responses also carry the older `error` and `fields`
members. The OpenAPI document describes them as deprecated.

Stable `type` URNs under `urn:umlaut:problem:`:
- `invalid-request` (400) and `invalid-query` (400, query pattern/params)
- `invalid-record` (400, `errors` array of `{field, message}`)
- `unauthorised` (401), `forbidden` (403), `not-found` (404)
- `conflict` (409, state conflicts and write lock busy)
- `precondition-failed` (412, failed `If-Match` check — nothing written)
- `rate-limited` (429, `Retry-After` header) and `internal-error` (500)

## Changelog

### v1 (current)

- Record endpoints: list, read, create, update, delete, publish, unpublish, discard, revisions,
  restore.
- Singleton and relation endpoints, sessions and API tokens, audit list.
- Errors are problem details (RFC 9457, ADR 0023). Older `error` and `fields` members stay during the
  migration window.
- `GET /{type}/schema`: JSON Schema 2020-12 of a type's data, closed objects, hidden fields left out (ADR 0021).
- Public reads show the version published last; an edit changes the draft only (ADR 0050).
- Uploads are drafts: the original and presets are served after the item is published.
- Hidden fields are left out of every response that carries a record, including write answers and revisions.
- Publish, unpublish, restore and discard run under the write lock.
- Records carry their draft revision as an `ETag`. Update, publish, unpublish, discard and restore accept `If-Match`; a stale revision gets `412` and changes nothing (ADR 0040).
- Partial updates use `PATCH /{type}/{id}` with `Content-Type: application/merge-patch+json` (RFC 7396: omitted keys kept, `null` removes key, arrays replace whole arrays; ADR 0076). Full-replacement `PUT /{type}/{id}` is deprecated in v1 (`Deprecation` header, removed in `/api/v2` after the ADR 0022 window).
- Contract 0.3.0 (breaking, ADR 0078): `DELETE /{type}/{id}` moves a record to the trash. `GET /{type}/trash` lists it, `POST /{type}/{id}/restore` brings a record back as a draft and `POST /{type}/{id}/purge` erases it.
- Deprecation and Sunset headers on routes marked deprecated (ADR 0022). No route is deprecated yet.
