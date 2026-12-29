# ADR 0012: Users, roles and permissions

- **Status:** Accepted (2026-12-21)
- **Date:** 2026-12-21
- **Behaviour:** `documentation/product/access.md` is the reference for every rule here.

## Context

umlaut has one admin token (ADR 0006). Any caller with it can do everything, and no action
can be traced to a person. Full parity (ADR 0009) needs editors who write but do not publish,
authors who see only their own records, field rules, and sign-in beyond a shared secret.

## Decision

### Users and sign-in

- A user has a unique login, display name, password hash (Argon2id, parameters stored with each
  hash) and a status (`active` or `disabled`).
- The first administrator is created from configuration when the user store is empty. No default
  account and no public registration.
- The last active administrator cannot be disabled or demoted.
- Operator recovery: a server-side command sets a new administrator password.
- Admin UI sessions: server-side, revocable, in an `HttpOnly`, `SameSite=Strict` cookie, with a
  CSRF token on every state-changing request.
- API access: personal tokens, 256 random bits, shown once, stored as SHA-256 digests, revocable,
  carrying the owner's role.
- Password reset by e-mail, two-factor sign-in (TOTP) and optional single sign-on (OIDC) are
  separate slices, each with its own acceptance list in `access.md`, section 5.

### Roles

- Built-in roles `admin`, `editor`, `viewer`. `admin` has every permission and cannot be locked out.
- Custom roles are stored and edited in the admin UI, without code changes. A role with users cannot
  be deleted.

### Permissions

- Permission matrix: role × content type × action (`create`, `read`, `update`, `delete`, `publish`)
  with scope `none`, `own` or `all`.
- Field rules: role × content type × field, each `editable`, `read-only` or `hidden`.
- A custom role without a matrix entry for a content type is denied for that type.
- Each record stores the ID of the user who created it; `own` compares against it.
- Content types may declare allowed roles per action in the model. An unknown role name stops
  the start. *(Never built; replaced by ADR 0080: the model does not name roles.)*
- Enforcement lives in the application service, so REST, GraphQL and the admin UI agree.

### Amendment (2026-12-21): reading drafts and built-in defaults

Reading drafts is the `read` action with scope `all`, not a separate `content.read_drafts`
permission. This follows the reference, where signed-in readers see drafts and anonymous callers
see published records only. Built-in defaults follow the reference too: `editor` may create,
read, update and publish; `viewer` may read. Custom roles start with no grants. Only the
administrator manages users, roles and grants, and the administrator cannot be restricted.

### Agent access

- Machine interface over JSON-RPC 2.0 with a personal token only. Modes `disabled`, `read_only`
  (default) and `draft_write`. Agents never publish. An environment setting can fix the mode.
  Details in `access.md`, section 6.

### Audit

- Every change to users, roles, permissions, tokens and sign-in settings is recorded with actor,
  time, action and target, after the change succeeds.

## Options considered

### Keep the single admin token

- Rejected. It cannot separate editors from publishers and gives no audit trail.

### Global roles only

- Rejected. Without per-type, per-scope and per-field rules, the editorial roles in full parity
  cannot be expressed.

### External identity provider only

- Deferred. Single sign-on is added as an optional layer over local accounts, so a provider outage
  never locks out every administrator.

## Consequences

- Every write names the user who made it, which is the base of the audit trail.
- Argon2id adds `golang.org/x/crypto`. Its module-graph size is checked when it is added.
- Ownership and field rules are checked on every request; storage holds an index on token hashes
  and on the record creator.
- Storage for users, roles, permissions, tokens and sessions follows the shared contract-test
  pattern (ADR 0008).
