# 0034 GraphQL alongside REST

- Status: Superseded in part by 0051 (not planned)
- Date: 2026-12-22

## Context

The REST API (ADR 0021, 0022) serves records today. Consumers that build pages want one query to fetch
a record with its relations, and typed client code. The parity scope (ADR 0009) lists a GraphQL API.

An earlier decision in the product line chose GraphQL as the only API. A later decision in the same line
reversed it and kept both transports. This record adopts the later decision, because umlaut already has
a REST contract and tests. It supersedes the earlier GraphQL-only choice, which umlaut never shipped.

## Options considered

1. GraphQL only. Removes the REST surface, but REST already has a contract, tests and consumers.
2. REST only, with expansion parameters. Simple, but nested reads become several requests or ad hoc
   parameters.
3. Both transports over the same application services, with GraphQL types derived from the content
   model.

## Decision

Option 3. GraphQL and REST are two transports over one set of services for querying, validation,
authorisation and publication visibility. A consumer sees the same records and the same visibility
through either. The administration panel may call the services in process.

- GraphQL types are generated from the content model, so a new collection gets a type without a
  hand-written schema.
- Reads and lists follow the same paging rules as REST (cursor paging, ADR 0021).
- Mutations go through the same validation and permission checks as REST writes.
- The OpenAPI document (ADR 0021) keeps describing REST. GraphQL has its own schema, generated from the
  same model.

## Consequences

- Each new content feature is added to the services once and reaches both transports.
- The GraphQL layer needs its own tests against the same visibility cases as REST.
- Consumers that need only REST are unaffected.
