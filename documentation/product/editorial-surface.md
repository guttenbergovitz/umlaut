# Editorial surface: umlaut and the reference CMS

What an editor can do in umlaut today, originally compared against the reference CMS (`seder` 0.57.1)
under ADR 0055. This page summarises the editor-facing surface only. For the complete feature
inventory see [parity.md](parity.md); for what to build next see [roadmap.md](roadmap.md) and beads.
Scope decisions follow ADR 0051 (AWS-first, landing-page estates), not full reference parity.

## Present in umlaut

- **Fields:** text, textarea, number, integer, boolean, select (with labelled options and selection
  limit), multiple-select, e-mail, URL, date, datetime (UTC), slug (with generation and uniqueness),
  `default` values, number `min`/`max`, field help and labels, editor visibility, `image` and `file`
  (with `accept` and `max_items` rules), `video` (YouTube/Vimeo), single and repeatable groups, typed
  blocks, table field, and relations with filters and inline drawer create/edit.
- **Page building:** written field order and labels inside blocks/groups; blocks added by type,
  collapsible, duplicable and reorderable; single groups; editor `tab`s; named collapsible `section`
  boxes with error badges; `hidden` fields inside blocks and groups preserved on save.
- **Rich text:** bold, italic, headings 2–4, lists, quote, links, images from the media library
  (validated against existing media), tables (header rows/columns, caption, no merged cells), YouTube
  and Vimeo video embeds, Google Maps and OpenStreetMap embeds (no provider HTML stored).
- **Media library:** card grid and table view, uploads from library and inline in the editor, upload
  picker drawer, alt text, focal point and non-destructive crop box, derivative presets, usage lookup.
- **Lifecycle and workflow:** draft and published `live` copy kept separate, publish and unpublish,
  discard after publish, changes after publication stay draft until republished, first/last published
  timestamps, revision history with author, compare revisions, restore revision, retention keeping
  latest published, optimistic concurrency on save (`If-Match`/revision pin), soft delete (Trash) with
  restore, `workflow: approval` before publication with `approve` right and dashboard approval queue.
- **Localisation:** locales in configuration, per-type policy, overlay storage, write translations in
  panel and API, locale switcher in the editor, translations follow draft/publish/revisions, fallback
  to base locale on reads.
- **Ergonomics:** duplicate, bulk actions, related record in drawer, command palette and title search
  in lists/pickers/palette (up to 50 matches by label or ID on options routes), unsaved-changes warning,
  SEO search snippet preview, API JSON view of draft vs public record, `Schema` page showing types and
  YAML config, mobile menu at 390 px.
- **Access, accounts and audit:** persisted accounts with disabled state, built-in and custom roles,
  per-type permissions (`own`/`all` scopes) and field-level rules (editable, read-only, hidden), admin
  sessions in HttpOnly cookies with CSRF, personal revocable hashed API tokens, Argon2id passwords,
  sign-in rate limit per IP and login with trusted-proxy handling, last-active-admin protection,
  TOTP two-factor auth with recovery codes, password reset by e-mail, optional OpenID Connect SSO
  (PKCE, nonce, local break-glass), audit log of admin/security events and `GET /api/v1/audit`.
- **Public forms (ADR 0059):** YAML-defined forms validated by the content validator, public submission
  endpoints with body/rate limits, honeypot and origin checks, submissions stored per form on SQLite,
  memory and DynamoDB, inbox in the panel, CSV export protected against spreadsheet formulas, read
  marks, SMTP notification to configured recipients, retention purge on write.
- **Delivery to consumers:** REST API under `/api/v1` with RFC 9457 problem details and OpenAPI contract
  tests, published-only public reads with `live` data, ETag/`If-Match`, declared access patterns,
  singleton routes, signed preview URLs and consumer-site draft preview, static JSON/Markdown/`llms.txt`
  public snapshot to directory or S3 with optional localisation paths.

## Built on local stacked branches — awaiting real-AWS proof

Implemented and verified locally and on LocalStack in 2026-12-28/29 stacked branches (ADRs 0069–0075 all Accepted; merge to `develop`/`main` pending batch approval; **not yet run against a real AWS account**):

- Public media on the static snapshot plane (ADR 0069): published preset WebP variants and originals in the public snapshot bucket with `assets` maps and public `html` URLs.
- Atomic DynamoDB slug claims and panel publish/discard/restore pinning (`If-Match`, `umlaut-ap5`), `412 precondition-failed` problem type, Secure session cookie behind trusted proxies, and JSON Merge Patch (`application/merge-patch+json`) with `PUT` deprecated (ADR 0076).
- Incremental snapshot delta outside the write lock (ADR 0070), snapshot contract and `snapshot_version` + `html` map (ADR 0075).
- Change-notification webhooks (ADR 0074) and pinned scheduled publication/expiry (ADR 0073).
- DynamoDB schema gate and non-HTTP `schema apply`/`reconcile` CLI (ADR 0071), Lambda CloudFront/WAF origin secret, Secrets Manager dynamic references, OIDC env, public forms opt-in and SES v2 mail with synchronous password-reset delivery (ADR 0072).

## Confirmed gaps still open

Checked against code and `parity.md` on 2026-12-29:

- Deployment run on a **real AWS account** with public pages and media served from S3 + CloudFront — milestone `umlaut-ic8` (requires owner AWS account and budget consent, `umlaut-ic8.1`).
- Public slug lookup route `GET /api/v1/{type}/by-slug/{slug}` from ADR 0038 (`umlaut-w2f`, `parity.md`).
- Navigation menus managed as content (`umlaut-1ro.11`, needs ADR — scheduled with first real site).
- Model-level `read_only` fields and date precision/`not_before` rules (`qah.8`, `qah.7`), `json` field (`qah.10` for json only), reusable content components (`qah.17`), schema split across files.
- Localised list results without underfilling pages, record scope per action (`none`/`own`/`all`) and `umlaut-8wp` permission refinements — see open checkboxes in [parity.md](parity.md).

## Not planned

Per ADR 0051–0053 (unless reopened by a new Accepted ADR):

- GraphQL (`/graphql`), full-text search over records and translations, arbitrary record filtering or
  sorting beyond declared access patterns (ADR 0052). Panel title search by substring (ADR 0063) IS
  built and separate from public FTS.
- PostgreSQL and MariaDB backends, legacy public HTML routes served by umlaut (`/{type}/{id}`),
  complex lease-fenced data migrators, full-store `verify` suites and embedded `bbolt` caching.
- Geocoding `location` fields without a concrete customer requirement (ADR 0053, ADR 0062).
- MCP server and AI assistant draft features (`tdt.30`, `tdt.31`, `y57.12`, `y57.13` deferred) — revisit
  only with a new Accepted ADR after rich text, snapshot contract and the AWS runtime have run on AWS.

Note: tables in rich text, the `table` field, YouTube/Vimeo embeds, map embeds and the `video` field were
excluded by ADR 0053 at the time, then **brought back into scope by ADR 0062 and ADR 0065** and shipped.
Forms are in scope per ADR 0044 and ADR 0059. They are no longer "not planned".
