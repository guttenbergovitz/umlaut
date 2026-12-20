# ADR 0005: In-memory repository behind an interface for the proof of concept

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The proof of concept needs to show the content model, validation, publication and the
HTTP API working together. Storage is a large decision with its own costs: SQLite
needs cgo or a large pure-Go port, and PostgreSQL needs a server.

## Options considered

### Option A: SQLite now

- Benefits: durable from the start.
- Costs and risks: a large dependency or cgo. Schema migrations before the model is
  stable.

### Option B: In-memory repository behind a Go interface

- Benefits: no new dependencies. The interface is the contract that a later SQLite
  or PostgreSQL implementation must satisfy.
- Costs and risks: data is lost on restart. Not usable for production.

## Decision

Use option B. The repository is an interface in `internal/content`. The proof of
concept ships one implementation, in memory. The same contract tests run against
every implementation.

A storage ADR follows before any durable backend is added.

## Consequences

- The proof of concept does not persist data. The README says so.
- The repository interface is kept small so a later backend is a single file.
