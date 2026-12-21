# ADR 0002: Contract-first: schemas and API contracts before code

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

The content model and the HTTP API are the product's public surface. Other systems
depend on them. If the code defines them by accident, every refactor can change
them.

## Options considered

### Option A: Code first, documentation afterwards

- Benefits: fastest start.
- Costs and risks: the contract is whatever the code does. Documentation drifts.

### Option B: Contract first, code checked against it

- Benefits: the contract is reviewed before anything depends on it. Tests can
  compare the implementation with the contract. Changes to the contract show up in
  review.
- Costs and risks: a contract change needs two edits: the contract and the code.

## Decision

Write the contract before the implementation, in `contracts/`:

- `contracts/content-types.example.yaml`: the content model format.
- `contracts/api/*.json`: request and response examples for each endpoint,
  checked by tests.
- `contracts/openapi.yaml`: the REST surface, when the endpoints exist.

A change to a contract goes in its own commit, before the code that implements it.

## Consequences

- Each endpoint has an example file that tests read. A response that differs from
  the example fails the test.
- No code generator is adopted yet. Generators add dependencies; revisit when the
  surface is large enough to justify one, in a new ADR.
