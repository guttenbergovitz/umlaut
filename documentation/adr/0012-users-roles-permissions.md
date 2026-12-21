# ADR 0012: Users, roles and permissions

- **Status:** Proposed
- **Date:** 2026-12-21

## Context

umlaut has one admin token (ADR 0006). Every caller who has it can do everything, and
no action can be traced to a person. Full parity (ADR 0009) needs editors who write but
do not publish, readers who see drafts, and people who manage other people.

## Decision (proposed)

### Users

- A user has an ID, a unique login name, a display name, a password hash and a status
  (`active` or `disabled`). A disabled user cannot authenticate, and their tokens stop
  working at once.
- Passwords are hashed with Argon2id. The parameters are stored with each hash so they
  can be raised later without invalidating existing passwords.
- The first administrator is created by a command, `umlaut user create --role admin`,
  run once on the server. There is no default password.

### Roles and permissions

Permissions are fixed names checked by the service layer, so REST, GraphQL and the admin
UI share one rule:

| Permission | Allows |
| --- | --- |
| `content.read` | Read published records |
| `content.read_drafts` | Read unpublished records and their revisions |
| `content.write` | Create and update records, unpublish, restore and discard |
| `content.publish` | Publish a record |
| `users.manage` | Create, disable and change roles of users |

Built-in roles, fixed in code:

- `admin`: all permissions.
- `editor`: read, read drafts, write, publish.
- `author`: read, read drafts, write. Cannot publish.
- `reader`: read.

Roles are not editable in this phase. A custom role would need its own ADR.

### Authentication

- API calls use a **personal API token**: 256 random bits, shown once, stored as a SHA-256
  hash. A token belongs to one user and inherits that user's role. A token can be revoked.
- The admin UI (later phase) uses a server-side session cookie with CSRF protection. That
  design gets its own section when the UI is built.
- The single admin token from ADR 0006 keeps working until the first user exists, then it
  is removed. Removal is a separate change.

### Where the rule lives

- The service layer checks the permission before it touches storage. Handlers only map
  the caller to a user; they never decide access by themselves.
- Public reads are the anonymous caller, who has `content.read` only.

### Storage

- Users, roles and token hashes live in the durable store and follow the same contract
  test pattern as records (ADR 0008).

## Options considered

### Keep the single admin token

- Rejected. It cannot separate editors from publishers and gives no audit trail.

### External identity provider only (OIDC)

- Deferred, not rejected. It fits organisations that already have one. It needs a
  provider to test against, so it follows the local model rather than replacing it.

### Users with roles and personal API tokens (proposed)

- Chosen. It is small, self-contained and covers parity for API use.

## Consequences

- Every write can name the user who made it. That is the base for the audit log (P4).
- Argon2id adds a dependency: `golang.org/x/crypto`. Its module-graph size is checked when
  added, as for the SQLite driver (ADR 0007).
- Token revocation and disabled users are checked on every request, so a lookup happens
  per call. The cost is small for a store with an index on the token hash.
- Login failures and rate limiting are not in this ADR. They follow once login exists.
