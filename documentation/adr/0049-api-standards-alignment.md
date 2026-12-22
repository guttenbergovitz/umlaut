# 0049 API standards alignment

- Status: Accepted (additive changes); breaking changes listed separately
- Date: 2026-12-22

## Context

The API has a contract (OpenAPI 3.1, ADR 0021) and problem details (RFC 9457, ADR 0023). An audit against
the common HTTP standards found gaps: updates use `PUT`; there is no entity tag or `If-Match`, so concurrent
edits can overwrite each other; list pages report `next_cursor` but no `Link` header; a `401` carries no
challenge; deprecation has no headers; and content types have no JSON Schema document of their own. The
goal is to match widely used standards where that costs nothing, and to make the remaining breaking
changes explicit.

## Options considered

1. Adopt JSON:API as the envelope. Consistent with a known spec, but changes every response shape and
   every existing client.
2. Keep the envelope and align the transport: HTTP semantics, conditional requests, link headers, JSON
   Merge Patch, JSON Schema and JSON Pointer. Standard parts, no change of shape.
3. Keep everything as it is. Simple, but diverges from what clients and tools expect.

## Decision

Option 2 now. JSON:API is not adopted as the envelope in v1; a JSON:API media type can be offered later as a
separate decision if a client needs it.

### Additive changes (v1, no breaking effect)

| Area | Standard | Change |
| --- | --- | --- |
| Partial update | RFC 7396 JSON Merge Patch | `PATCH /api/v1/{type}/{id}` with `application/merge-patch+json`. Omitted fields keep their value, `null` clears a field (ADR 0040). |
| Concurrency | RFC 9110 `ETag` and `If-Match` | Records return an `ETag` for the draft revision. `PATCH` and publish accept `If-Match`. A mismatch is `412 Precondition Failed`. |
| Paging | RFC 8288 `Link` | List responses with a next page add `Link: <...>; rel="next"`. `next_cursor` stays. A boolean `has_next` may be added beside `items`. |
| Auth challenge | RFC 6750 | A `401` carries `WWW-Authenticate: Bearer`. |
| Deprecation | RFC 9745 `Deprecation`, RFC 8594 `Sunset` | `PUT` on records is marked deprecated in favour of `PATCH` once `PATCH` exists. |
| Schemas | JSON Schema 2020-12 | Each type has a published JSON Schema at `GET /api/v1/{type}/schema`, generated from the content model. The YAML model stays the authoring format. |
| Error locations | RFC 6901 JSON Pointer | Field errors carry a pointer such as `/sections/1/heading`, alongside the existing field path. |

### Breaking changes (not made in v1)

- Status `422` for semantic validation errors, instead of `400` (RFC 9110 names `422` for this). ADR 0021
  keeps `400` until a major version.
- Removing `PUT` on records. It stays, deprecated, until the next major version.
- A JSON:API envelope or media type. Separate decision.

## Pre-1.0 note

The v1 API has no external consumers yet. The breaking changes above are therefore made directly, before
1.0, and each one is recorded in the changelog with its replacement. This removes the need for a v2 for
these changes; after 1.0 the usual deprecation policy applies (ADR 0022).

## Consequences

- Clients can cache, conditionally update and page with the tools they already use.
- Concurrency becomes safe for editors: a stale publish or update fails instead of overwriting.
- Each additive change gets a contract entry and a test before the implementation (ADR 0002, 0003).
- ADR 0040 and ADR 0041 are amended: failed publish preconditions return `412`, and paging is reported in the
  `Link` header and the body rather than in a `meta` object.
