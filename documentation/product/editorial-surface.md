# Editorial surface: umlaut and the reference CMS

What an editor can do, checked against the code of umlaut and the documents of the reference CMS
(seder 0.57.1). The order of work follows ADR 0055. Tasks are in beads.

## Present in umlaut

- Fields: text, textarea, number, boolean, select, date, datetime, slug, rich text, groups, typed
  blocks, relations, image and file.
- Rich text: bold, italic, headings 2 to 4, lists, quote, link.
- Media library: upload, thumbnails, alt text, focal point, crop, derivative presets.
- Lifecycle: draft and publish, unpublish, discard, revision history with restore, trash, optimistic
  concurrency, signed preview token.
- Ergonomics: duplicate, bulk actions, related record in a drawer, command palette, unsaved-changes
  warning, search snippet preview.
- Administration: users, roles with scopes and field rules, two-factor sign-in, single sign-on, audit
  log.

## Missing

Page building (walk-through of 2026-12-27) comes first now; see [roadmap.md](roadmap.md). Several rows below
have been delivered since this table was written; beads and [parity.md](parity.md) show the current state.

| Capability | State in umlaut | Wave |
| --- | --- | --- |
| Insert an image into rich text | the format and renderer accept images; the toolbar has no control | 1 |
| Upload a file from the record form | the picker offers only files already in the library | 1 |
| Write translations | storage and `?locale=` reads exist; neither the panel nor the API writes them | 1 |
| Open a draft in the real site | the preview link returns JSON | 1 |
| Compare revisions | list and restore only | 2 |
| See where a record or file is used | only a refused delete names the first user | 2 |
| Recent changes on the dashboard | none | 2 |
| Integer, e-mail, URL and multiple-select fields | none | 2 |
| Field placement: sidebar, sections | sidebar and tabs; no named sections | 2 |
| Approval before publication | none | 3 |
| Scheduled publication and expiry | none | 3 |
| Navigation menus | none | 3 |
| Password reset by e-mail | an administrator sets the password | 3 |
| Reusable field components, split schema files | none | 3 |

## Not planned

These exist in the reference CMS and stay out under ADR 0053: GraphQL, full-text search, forms,
webhooks, the MCP server, the AI assistant, tables, video and map embeds, location and video fields.
Forms, webhooks, scheduling and MCP may return, each with its own ADR.
