# 0023 Problem details for API errors

- Status: Accepted
- Date: 2026-12-22

## Context

API errors are currently written as `{"error": "<message>"}`, or with a `fields` array for
validation. Each handler chooses its own message text, and clients cannot tell error types apart
except by string matching. Validation problems name a field, which is useful, but the shape is
not standard.

## Options considered

### Option A: Keep the current shape

- Benefits: no change for existing clients.
- Costs and risks: no standard, and clients keep matching message strings.

### Option B: RFC 9457 problem details

- Benefits: a standard media type (`application/problem+json`) with `type`, `title`, `status`
  and `detail`. Tools know how to read it. The `type` URI is stable, so clients can branch on it
  and not on text.
- Costs and risks: a breaking change for clients that read `error`. The fix is a deprecation
  window under ADR 0022.

## Decision

**Option B.** Every error response with a body uses `application/problem+json` with:

- `type`: a stable URI under the `urn:umlaut:problem:` namespace (for example
  `urn:umlaut:problem:invalid-record`, `...:invalid-query`, `...:not-found`, `...:conflict`,
  `...:unauthorised`, `...:forbidden`). A URN keeps the type stable without owning a domain.
- `title`: a short fixed text for the type.
- `status`: the HTTP status code.
- `detail`: an explanation for the specific request, without internal detail.
- `errors`: for validation, an array of `{"field": "...", "message": "..."}`. This is the only
  extension member.

Until the migration is released, responses keep the current `error` and `fields` members next to
the new ones. The old members are removed in the next major version, under ADR 0022.

## Consequences

- The OpenAPI document gains one shared `Problem` schema, and every error response refers to it.
- Handlers call one error writer. Ad hoc JSON errors are not allowed.
- The problem `type` URIs are documented in `documentation/reference/api.md`.
- The migration touches every error call site and their tests. It is tracked as an issue.
