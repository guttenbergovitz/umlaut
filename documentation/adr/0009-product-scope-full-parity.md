# ADR 0009: Product scope is full parity with the reference CMS

- **Status:** Accepted
- **Date:** 2026-12-21

## Context

umlaut began as a proof of concept with a small surface: a schema, in-memory records,
and a single admin token. Its scope was left open (`umlaut-0kk`). Choosing between a
small CMS and a full one changes the phase order, the storage choice and the access model.

## Decision

umlaut aims at full feature parity with the reference CMS, as listed in
`documentation/product/parity.md`. Phases P0 to P4 follow that inventory in order.

## Consequences

- Query needs are relational: filtering on arbitrary fields, joins across revisions,
  translations and users, substring and full-text search. Storage must support SQL.
  Key-value stores (for example bbolt) and DynamoDB are not candidates for the main backend.
  The analysis is in the research notes and conversation record; they can be added to
  `documentation/research/` if needed.
- Storage backends follow ADR 0007 (SQLite, pure-Go or WebAssembly driver, no cgo) and
  ADR 0008 (one package per backend, one shared contract suite). ADR 0008 remains Proposed
  until a driver is chosen for PostgreSQL and MariaDB.
- Phases P1 to P4 each start with an ADR before code, as the process requires.
- Backup and restore (Litestream is a candidate) are part of P4 and need their own ADR.
- Parity is measured against the inventory. The inventory is updated when a row changes
  status, not when a new idea appears.
