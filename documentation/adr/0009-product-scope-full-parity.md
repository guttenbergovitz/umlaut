# ADR 0009: Product scope is full parity with the reference CMS

- **Status:** Superseded in part by 0051 (scope is no longer full parity)
- **Date:** 2026-12-21

## Context

umlaut began as a proof of concept with a small surface: a schema, in-memory records,
and a single admin token. Its scope was left open (`umlaut-0kk`). Choosing between a
small CMS and a full one changes the phase order, the storage choice and the access model.

## Options considered for the main store

### Embedded key-value store (bbolt)

- Rejected. It is small, pure Go and transactional, but it has no SQL, no secondary
  indexes and no substring or full-text search. Full parity would mean building a query
  engine on top of it, which duplicates what a SQL engine already provides.

### DynamoDB

- Rejected as the main store. It is cheap at low traffic, but filtering on arbitrary
  fields needs one global secondary index per field, and substring search needs a
  separate service. It is also available only on AWS, which conflicts with the
  self-hosted principle.
- It stays possible as an optional backend later, if a customer asks for it, behind
  the same repository contract. It would not be the default.

### SQL stores (SQLite, PostgreSQL, MariaDB)

- Chosen. They answer the query shapes parity needs and run self-hosted. SQLite is the
  default (ADR 0007). PostgreSQL and MariaDB follow ADR 0008.

## Decision

umlaut aims at full feature parity with the reference CMS, as listed in
`documentation/product/parity.md`. Phases P0 to P4 follow that inventory in order.

## Consequences

- Query needs are relational: filtering on arbitrary fields, joins across revisions,
  translations and users, substring and full-text search. Storage must support SQL.
  Key-value stores (for example bbolt) and DynamoDB are not candidates for the main backend
  for that reason.
- Storage backends follow ADR 0007 (SQLite, pure-Go or WebAssembly driver, no cgo) and
  ADR 0008 (one package per backend, one shared contract suite). ADR 0008 remains Proposed
  until a driver is chosen for PostgreSQL and MariaDB.
- Phases P1 to P4 each start with an ADR before code, as the process requires.
- Backup and restore (Litestream is a candidate) are part of P4 and need their own ADR.
- Parity is measured against the inventory. The inventory is updated when a row changes
  status, not when a new idea appears.
