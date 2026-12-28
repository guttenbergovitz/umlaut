# ADR 0076: JSON Merge Patch with legacy PUT kept during deprecation

- **Status:** Accepted
- **Date:** 2026-12-28

This record settles the partial-update part of ADR 0040 against ADR 0022 (versioning and deprecation).
It implements the `PATCH` decision of ADR 0040 and ADR 0049 while keeping existing `PUT` callers working
during a deprecation window. On acceptance, ADR 0040's status becomes `Superseded in part by 0076`.

## Context

ADR 0040 (2026-12-22) decided that updates are partial JSON Merge Patch and that "full replacement is not
offered"; ADR 0049 repeated `PATCH` with `If-Match` in its standards table. The code and
`contracts/openapi.yaml` shipped only `PUT` with full replacement of the draft's data map (preserving
only role-protected field values). That divergence (`umlaut-32q`) means an API caller sending one field to
change a title silently deletes omitted fields such as `summary` or `author`.

Meanwhile `PUT` has been documented and used. Removing or silently changing `PUT`'s semantics without an
ADR deprecation window contradicts ADR 0022's rule that routes inside `/api/v1` deprecate with headers
before removal rather than breaking callers overnight.

On 2026-12-28 the owner chose to implement JSON Merge Patch (`PATCH`, more idiomatic partial update) and
keep `PUT` available during its deprecation window (option A).

## Options considered

### Option A: Add `PATCH` with `application/merge-patch+json` and deprecate `PUT` for v1

- Benefits: delivers ADR 0040/0049's partial update, RFC 7396 semantics are clear (`null` removes a field,
  omitted keys stay, arrays replace whole arrays); zero breaking change for current `PUT` callers; fits
  ADR 0022's deprecation mechanism already built (`deprecations` map, `Deprecation` RFC 9745 header and
  `deprecated: true` flag check in tests).
- Costs and risks: two write routes on `{type}/{id}` coexist during the window; clients should migrate to
  `PATCH`.

### Option B: Change `PUT` itself to behave as Merge Patch (or remove it immediately)

- Benefits: only one write verb on the record URL.
- Costs and risks: silently changes `PUT` meaning (existing full-document `PUT` callers omitting fields
  would now have them kept — surprising either way), or removes `PUT` before a deprecation window. Both
  conflict with ADR 0022 and the owner's choice of non-breaking introduction.

### Option C: Keep full `PUT` only and amend ADR 0040 to drop Merge Patch

- Benefits: no new route.
- Costs and risks: rejected by the owner on 2026-12-28; external callers keep having to fetch and resend
  whole documents to change one field.

## Decision

Option A.

1. **`PATCH /api/v1/{type}/{id}`** accepts `Content-Type: application/merge-patch+json` (parameters such as
   `charset=utf-8` allowed). The top-level JSON body must be an **object**; non-object JSON, `null` bodies or
   malformed JSON return `400` (`urn:umlaut:problem:invalid-request` or field validation errors). A missing
   or different media type returns `415` (`urn:umlaut:problem:invalid-request`).
2. **Merge semantics (RFC 7396):**
   - keys omitted from the patch keep their stored draft values;
   - a `null` patch value **removes** that key from the object (so clearing an optional field removes it
     rather than storing `null`; a required field receiving `null` fails validation with `400`);
   - when both the stored value and the patch value for a key are objects, merge recursively; otherwise
     replace the stored value — arrays (including `blocks` and repeatable fields) are **replaced whole**,
     never concatenated or index-merged.
   - The merge into stored `data` runs **under the service write lock** together with `If-Match` revision
     pinning (`ExpectRevision`), field validation, generated slugs and slug-claim storage in the repository
     write — so concurrent updates to different fields never lose each other.
3. **Permissions and output:** same rules as `PUT`: requires `update` permission and record scope, role
   `read-only`/`hidden` fields cannot be changed by the patch (`403` when a patch attempts to change one;
   omitted protected fields keep their latest stored value). Response `200` returns the visible draft
   record with its fresh `ETag` and leaves `published` state unchanged. `If-Match` mismatch answers `412`
   with `urn:umlaut:problem:precondition-failed` and writes nothing.
4. **`PUT` deprecation (amends ADR 0040's "Full replacement is not offered" sentence for the window):**
   `PUT /api/v1/{type}/{id}` remains a full replacement for v1 during its deprecation window, is marked
   `deprecated: true` in OpenAPI and answers with the `Deprecation` header (RFC 9745 structured date). No
   fixed `Sunset` date is declared yet (per ADR 0022 and `deprecation.go`, `Sunset` is omitted until a
   removal date is set); removal is for the next major API version (`/api/v2`), respecting ADR 0022's
   minimum six-month window from the first release that ships the deprecation.

## Consequences

- `contracts/openapi.yaml` gains `patch` (`operationId: patchRecord`, media type
  `application/merge-patch+json`) and `deprecated: true` on `put`; its `info.version` increments from
  `0.1.0` to `0.2.0` (additive change within v1 per ADR 0022). Contract commit lands before code.
- `internal/content` gains `Service.MergePatch` with pure map-merge semantics sharing the update pipeline
  under one write lock; `internal/httpapi` gains the `PATCH` route and one `deprecations` entry (satisfying
  `TestOpenAPIContract_DeprecatedFlagMatchesRoutes`).
- `documentation/reference/api.md` and the public site API pages document `PATCH`, `PUT` deprecation and
  `415` / `412` problem types; `parity.md` marks JSON Merge Patch partial updates delivered once merged.
- Follow-up after the window and before any `/api/v2`: decide removal of `PUT` and fixed `Sunset` date via
  the release process (no separate issue needed until removal is scheduled).
