# 0017 Admin panel architecture

- Status: Accepted
- Date: 2026-12-21

## Context

The admin panel covers the same screens and workflows as the reference CMS: records, editor,
revisions, review, schedule, media, forms, settings (users, roles, audit, schema view, trash,
webhooks, AI, MCP, second factor, OIDC), and command palette. The panel is server-rendered Go, and
every rule it shows is enforced by the domain services, not by the page.

Scope is the full reference panel. Screens whose backend features are not built yet are not
stubbed; they wait for their backend item (see the epic's dependencies).

## Layers

Dependencies point inward only.

1. **Domain and application**: `internal/schema`, `internal/content`, `internal/identity`,
   storage in `internal/store/...`. No imports of presentation packages.
2. **Presentation adapter**: `internal/admin`. HTTP handlers per screen group, request parsing,
   view-model mapping, error-to-status mapping. Depends on domain packages through small
   interfaces declared in `internal/admin` (consumer-side), so each handler sees only what it uses.
3. **UI kit**: `internal/ui`. templ components, layout, design tokens. Takes plain props defined in
   `internal/ui`. No imports of domain or admin packages, so it can move to its own repository.

The admin package mounts under `/admin/` in the same binary and reuses the identity sessions and the
CSRF guard (ADR 0013). Domain packages do not know that the admin exists.

## Rules

- Handlers use the standard library `net/http` and `http.ServeMux` patterns; no framework.
- Forms: POST, then redirect (PRG). A validation failure re-renders the form with status 422 and
  keeps the submitted values.
- Every mutating form carries the CSRF token; a missing or wrong token is refused.
- The page never decides a permission. It asks the service and hides controls the viewer's policy
  does not allow; the service still refuses the action.
- Pages work without JavaScript. Drawer, command palette and inline pickers are progressive
  enhancements in small vanilla scripts. *(Replaced by ADR 0081: some fields need JavaScript, and a save without it
  loses nothing.)*
- Static assets are embedded with `embed`. Design tokens are copied from the shared repository by a
  task; a test fails when the copy is stale.

## Testing

- Components: golden HTML tests in `internal/ui` (test-first, ADR 0003).
- Handlers: `httptest` against the in-memory repository; one smoke test per screen group against
  SQLite.
- Architecture: a test fails when `internal/ui` imports a domain or admin package, or when a domain
  package imports `internal/admin` or `internal/ui`.

## Decision

Adopt the layers above. Templ is the renderer (ADR 0016). The admin is one package tree under
`internal/admin` with one sub-package per screen group, and `internal/ui` is the kit.

## Consequences

- Adding a screen means adding a handler file, its view model and its components; no domain change.
- The architecture test keeps the layers honest across the whole panel.
- A screen that needs a backend feature stays blocked until that feature has a bead.
