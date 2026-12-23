---
title: "API"
description: "Read and write records over the versioned REST API."
weight: 60
aliases:
  - "/guide/api/"
---

The API is how your build and your apps read published content, and how integrations write drafts. It is versioned and has a contract, so a client can be built against the OpenAPI file instead of guessed at.

**Use this when** a static build, an app or a script reads or writes content.
**Not here** you need GraphQL or full-text search today. Neither is built.

The API is at `/api/v1`. Its contract is [`contracts/openapi.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/contracts/openapi.yaml), OpenAPI 3.1, and a test fails when a route and the contract differ.

## Authentication

- **Reads** of published records need no token. A public read shows the version published last; an edit
  changes the draft until the record is published again.
- **Hidden fields** are left out of every response that carries a record: reads, writes, publish, restore and the revision history. A role sees only what its field rules allow.
- **Versions.** A record's answer carries its draft revision as an `ETag`, such as `"3"`. A write can send it back as `If-Match`: if the draft has moved on, the write is refused with `412` and nothing changes. Without `If-Match` a write applies to the current draft.
- **Failed tokens** are limited per client address, like failed sign-ins: after repeated wrong bearer tokens an address gets `429` with `Retry-After`, even for a right token, until the window passes.
- **Writes** need `Authorization: Bearer <token>`. The administrator token comes from `UMLAUT_ADMIN_TOKEN`; tokens created on the Account page work too, within their role.

## Records

| Method and path | Does |
| --- | --- |
| `GET /api/v1/{type}?pattern=…` | lists records through a declared access pattern, cursor-paged |
| `POST /api/v1/{type}` | creates a draft; `201` with `Location` |
| `GET /api/v1/{type}/{id}` | reads a record |
| `GET /api/v1/{type}/schema` | JSON Schema 2020-12 of the type's data |
| `PUT /api/v1/{type}/{id}` | replaces the draft's fields |
| `DELETE /api/v1/{type}/{id}` | deletes; `204` |
| `POST /api/v1/{type}/{id}/publish` | publishes the draft |
| `POST /api/v1/{type}/{id}/unpublish` | hides the record |
| `POST /api/v1/{type}/{id}/discard` | drops the draft |
| `GET /api/v1/{type}/{id}/revisions` | lists revisions |
| `POST /api/v1/{type}/{id}/revisions/{seq}/restore` | restores a revision |
| `GET /api/v1/{type}/options` | picker choices for relations |

Singletons have `GET /api/v1/{type}/singleton`. Users, roles, tokens and the audit log have their own paths under `/api/v1`; see the contract for each.

## Conventions

- Timestamps are RFC 3339 in UTC.
- Every list is cursor-paged. Offset paging is not offered (see [ADR 0021](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0021-api-standards.md)).
- A list reads through an access pattern (`pattern=`). Each collection has the implicit pattern `all`, in ID order; the content model declares more. A pattern sets the order and names the filter fields, which are query parameters (`?pattern=by_status&status=live`). A list with no pattern, an undeclared one, a field the pattern does not name, or a free `sort`, `filter[…]` or `q` is refused with `400` (see [ADR 0052](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0052-declared-access-patterns.md)).
- A page holds 20 records by default and at most 100 (`limit`, set per collection in the content model).
- `400` means an invalid record or query, `401` and `403` are for authentication and permission, and `409` is a conflict.
- Errors are [RFC 9457 problem details](../../reference/api-errors/).

## Versions

The version is in the path. A breaking change needs a new version, and a deprecated one is announced before it goes (see [ADR 0022](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0022-api-versioning-and-deprecation.md)).
