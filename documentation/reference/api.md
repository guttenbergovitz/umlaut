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
| Errors | RFC 9457 `application/problem+json` | Planned (ADR 0023) |
| Deprecation | `Deprecation` and `Sunset` headers | Planned (ADR 0022) |

JSON:API is not used (ADR 0021).

## Errors

Target shape, from ADR 0023:

```json
{
  "type": "urn:umlaut:problem:invalid-record",
  "title": "Invalid record",
  "status": 422,
  "detail": "2 fields need correcting",
  "errors": [{ "field": "title", "message": "is required" }]
}
```

Content type: `application/problem+json`. Until the migration ships, responses also carry the
current `error` and `fields` members.

## Changelog

### v1 (current)

- Record endpoints: list, read, create, update, delete, publish, unpublish, discard, revisions,
  restore.
- Singleton and relation endpoints, sessions and API tokens, audit list.
- Errors use `{"error": ..., "fields": ...}`. The problem format is planned (ADR 0023).
