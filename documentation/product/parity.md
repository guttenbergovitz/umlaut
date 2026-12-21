# Feature parity inventory

Scope: full parity, decided in ADR 0009.

This page lists the capabilities a complete umlaut needs, with the state of the code at
the time of writing. It is the input for the parity epic in the issue tracker. Each row
gets a status and a phase. Status values: **Done**, **Partial**, **Missing**.

Phases order the work. A phase starts when the phase before it is done.

- **P0 Foundation:** schema field kinds, the full record lifecycle and query shape.
- **P1 Access:** users, roles, sessions and permissions.
- **P2 Delivery:** GraphQL and public rendering.
- **P3 Content depth:** locales, media, rich text and relations.
- **P4 Operations:** storage backends, audit, webhooks, scheduling and review.

## Capability matrix

| Capability | Status | Phase | Notes |
| --- | --- | --- | --- |
| Content model in YAML, strict parsing | Done | P0 | `internal/schema`, `Load` rejects unknown keys. |
| Field kinds: text, textarea, number, boolean | Done | P0 | Validation in `Collection.Validate`. |
| Field kinds: select, date, datetime, slug | Missing | P0 | Needed before admin forms. |
| Field kinds: relation (reference to another type) | Missing | P3 | Needs cross-type validation. |
| Repeatable collection fields | Missing | P3 | Nested validation. |
| Schema change gate (hash or diff) | Missing | P0 | Protects stored data when the model changes. |
| Create, read, list, publish by REST | Done | P0 | `internal/httpapi`, OpenAPI in `contracts/`. |
| Update and unpublish by REST | Missing | P0 | Repository has `Update`; not exposed. |
| Discard draft, revision history | Missing | P0 | Needed for safe editing. |
| List filtering, sorting, pagination | Missing | P0 | `List` returns all records of a type. |
| Public and admin reads | Done | P0 | Drafts visible only with the admin token. |
| Single admin token | Partial | P1 | ADR 0006. No users. |
| Users, roles, sessions, permissions | Missing | P1 | Needs its own ADR before code. |
| GraphQL reads and mutations | Missing | P2 | Same service layer as REST. |
| Public rendering and templates | Missing | P2 | Headless first; optional. |
| Locales and translations | Missing | P3 | |
| Media library and uploads | Missing | P3 | |
| Rich text | Missing | P3 | Start with a validated text subset. |
| Storage: memory | Done | P0 | `content.MemoryRepository`. |
| Storage: SQLite | Done | P0 | `internal/store/sqlitestore`, ADR 0007. Wired behind `serve --db`. |
| Storage: PostgreSQL, MariaDB | Missing | P4 | ADR 0008 (proposed). |
| Full-text search | Missing | P4 | |
| Webhooks | Missing | P4 | |
| Audit log | Missing | P4 | |
| Scheduled publishing | Missing | P4 | |
| Review workflow | Missing | P4 | |
| Command-line `init` and `serve` | Partial | P4 | `serve` only. |
| Backup and restore | Missing | P4 | Litestream is a candidate; no decision yet. |

## Order of work

1. P0: finish the field kinds, expose update, unpublish and discard, add pagination and filtering.
2. P1: write the access ADR, then implement users and roles.
3. P2: GraphQL on the existing service layer.
4. P3: locales, media, relations, rich text and collections.
5. P4: operations.

Each item is built test-first and contract-first, as the ADRs require.
