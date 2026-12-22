# 0021 API standards: OpenAPI 3.1, HTTP semantics and JSON Schema

- Status: Accepted
- Date: 2026-12-22

## Context

The REST API is the contract that clients, codegen and integrations depend on. It needs one
written set of standards, so that new endpoints follow the same rules and the contract can be
checked by tools. Umlaut already writes `contracts/openapi.yaml` by hand (ADR 0002), uses
RFC 3339 timestamps and cursor paging, but has no written standard and no decision on JSON:API
or JSON Schema.

## Options considered

### Option A: JSON:API

- Benefits: a formal envelope (`data`, `attributes`, `relationships`, `included`) with
  conventions for linkage and sparse fieldsets.
- Costs and risks: every record is wrapped in attributes and relationship objects. Clients
  need extra code for small payloads, and the envelope does not match the flat record model in
  `contracts/content-types.example.yaml`. Umlaut's relations are plain ID references (ADR 0015),
  which JSON:API would wrap in two levels of objects.

### Option B: Resource-oriented JSON with OpenAPI 3.1 and RFC 9457 errors

- Benefits: flat records that match the content model, HTTP semantics from RFC 9110, problem
  responses from RFC 9457 (ADR 0023), and a machine-readable contract from OpenAPI 3.1, whose
  schemas are JSON Schema 2020-12. Tools generate clients and validate responses.
- Costs and risks: no standard relationship envelope. Clients resolve references themselves, or
  use an explicit expansion parameter if one is added later (its own decision).

## Decision

Umlaut uses **Option B**. The standards are:

1. **Contract:** OpenAPI 3.1 in `contracts/openapi.yaml` is the source of truth for the HTTP
   API (ADR 0002). Every route in the router appears in the document, and a test fails when
   they differ.
2. **Schemas:** the schemas inside the OpenAPI document are JSON Schema 2020-12, as OpenAPI 3.1
   defines. Content types map to JSON Schema documents (ADR 0023 is for errors; content-type
   schemas follow the content model in ADR 0004).
3. **HTTP semantics:** RFC 9110 verbs and status codes. `201` with `Location` on create, `204`
   on delete, `409` for conflicts, `400` for invalid records and queries, `401` and `403` for auth.
   Status 422 is not used inside v1, because changing 400 to 422 would be a breaking change (ADR 0022).
4. **Timestamps:** RFC 3339, in UTC.
5. **Pagination:** cursor-based for every list. Offset paging is not offered. A list response
   carries `next_cursor`, and it is empty on the last page.
6. **Not adopted:** JSON:API. A different envelope needs its own ADR and would supersede this one
   for the affected endpoints.

## Consequences

- Each new endpoint changes `contracts/openapi.yaml` first, then code (contract-first).
- Contract tests validate responses against the document with kin-openapi
  (`internal/httpapi/contract_validation_test.go`). Every route in the route table is asked with
  and without the admin token, and each answer must match its operation. The route list comes from
  the same table the router registers (`internal/httpapi/routes.go`), so a new route cannot skip
  the check.
- The content-type JSON Schema is served at `GET /api/v1/{type}/schema` (2020-12, closed objects,
  hidden fields left out). It is generated from the content model, so it cannot drift from the model.
- Clients built on the current shapes keep working. This ADR only makes the rules explicit.
