# Feature list for full parity

Scope: the AWS-first direction (ADR 0051, ADR 0052, ADR 0053), not full parity with the reference CMS. Each line is one feature. `[x]` means it works in umlaut
today with tests; `[ ]` means it does not exist yet. Phases are in `parity.md` history only;
the order of work is in [roadmap.md](roadmap.md).

The list is built from the decisions and features the reference CMS already has, trimmed to what
serves landing-page estates, editorial roles, and static output. Each item is refined with its
acceptance criteria before work starts.

Not planned (ADR 0051, ADR 0052, ADR 0053): GraphQL, full-text search over records and
translations, arbitrary filtering/sorting of records, PostgreSQL and MariaDB backends, legacy public
HTML routes (`/{type}/{id}`), complex multi-file data migrators with lease-fenced locks, full-store
`verify` suites, embedded `bbolt` caching, and geocoding `location` fields without a concrete customer
requirement (ADR 0053, ADR 0062). Tables in rich text, the `table` field, video and map embeds and the
`video` field were later brought back in scope by ADR 0062 and ADR 0065 and are delivered below.
Forms are in scope per ADR 0059. Lists use declared access patterns instead.

## 1. Content model

- [x] Collections defined in YAML, strictly parsed
- [x] Text, textarea, number, boolean fields
- [x] Select field with a fixed option list
- [x] Date, datetime (UTC only) and slug fields
- [x] Repeatable fields holding a list of plain values of one field type, with max_items
- [x] Repeatable collection fields with ordered nested entries (one level, objects), with max_items
- [x] Typed block fields (ordered blocks, each with its own fields; one level, no nested blocks)
- [x] Relation fields with declared target types (single or multiple references, checked on write)
- [x] Filtered choices in relation pickers (equality filter on a relation, checked on save and in pickers; ADR 0024)
- [x] Inline creation and editing of related records for single choices, in the drawer (ADR 0025); multiple choices still create inside the form
- [x] Refuse deletion of a record that is referenced (409, names the first blocker)
- [x] Singleton records (for example site settings): at most one record, atomic create, GET /api/v1/{type}/singleton
- [x] Taxonomies and optional hierarchical vocabularies, assigned through relations (flat and hierarchical; loops refused)
- [x] Record labels: collection label as a field or {field} pattern, then title, name, ID
- [x] Reference pickers and list labels over an options route (up to 50 matches, by label or ID)
- [x] Field labels, help text and editor visibility
- [x] Field defaults and placement via editor tabs and named collapsible sections (v0.41, ADR 0061, ADR 0066)
- [x] Labels and written field order inside blocks and groups
- [x] Images, files and relations inside blocks and groups
- [x] Block editing: add by type, collapse, duplicate and reorder
- [x] Validation errors and required marks at the field
- [x] Single groups and editor tabs
- [x] Named and collapsible sections inside a tab
- [x] Integer, e-mail, URL and multiple-select fields
- [x] Slug generation from a source field (ASCII words; suffix -2, -3 on collision; explicit slugs kept)
- [x] Slug uniqueness, enforced by storage
- [x] Schema change gate for breaking changes on SQLite and DynamoDB (ADR 0010, ADR 0071 — DynamoDB baseline in identity table, `--accept-schema-change` / `UMLAUT_ACCEPT_SCHEMA_CHANGE` override, baseline saved after successful startup)
- [x] Explicit non-HTTP provisioning CLI `umlaut schema apply` and `umlaut schema reconcile` (ADR 0071): creates tables, adds missing GSIs sequentially with ACTIVE waits and key backfill on existing items, runs schema gate before baseline save, rebuilds public snapshot and slug claims under installation write lock without starting an HTTP server
- [ ] Schema split across several files
- [x] Reusable content components: a record chosen in a block (ADR 0079)
- [ ] Integration data fields and configuration constants
- [ ] Opt-in schema editing in development

## 2. Rich content

- [x] Structured rich text, with a validated subset
- [x] Images inside rich text
- [x] Tables inside rich text
- [x] Table field
- [x] Field defaults, and limits on numbers
- [x] Select options with labels, and a limit on a multiple selection
- [x] Accepted formats and a count limit on image and file fields
- [x] Video embeds inside rich text
- [x] Map embeds inside rich text
- [ ] Markdown authoring alongside structured rich text
- [x] Preset for search-engine metadata fields
- [x] Find records by title in the panel: lists, pickers and the command palette (ADR 0063)

## 3. Localisation

- [x] Locales declared in configuration
- [x] Localisation policy per content type (declared; `document` mode cannot be edited yet)
- [x] Translations stored as overlays on the base record (storage only)
- [x] Localised lookup with fallback to the base locale
- [ ] Localised list results without underfilling pages
- [x] Write translations through the API (ADR 0056)
- [x] Write translations in the editor (ADR 0056)
- [x] Translations follow draft, publish and revisions (ADR 0056)

## 4. Media

- [x] Media library with uploads, original files and metadata (title, alt text, focal point, validated to [0, 1])
- [x] Non-destructive crop box (ADR 0028)
- [x] Derivative images from presets, with stable URLs (ADR 0027)
- [x] Derivative generation safe under concurrent requests (ADR 0026, single flight and bounded slots)
- [x] Media library as a card grid with thumbnails, status and size, table on request (ADR 0029)
- [x] Editor preview with focal point and crop controls, file facts and public URL (ADR 0029)
- [x] Read-only file fields in the media editor, and submit-on-choice upload (ADR 0029)
- [ ] Low-quality placeholder preset
- [x] File and image fields that reference the library
- [x] Inline upload inside editorial fields (ADR 0057)
- [x] Insert images into rich text from the editor (ADR 0057)
- [ ] Downloadable documents
- [ ] Private storage for uploads from public forms

## 5. Editorial workflow

- [x] Draft and published states; publish and unpublish
- [x] Changes made after publication stay as draft until published
- [x] Revision history on every write
- [x] History names who saved each version
- [x] Restore an earlier revision (recorded as a new revision)
- [x] Discard changes made after the last publication
- [x] First and last publication times on each record, as RFC 3339 timestamps
- [x] Retention limit for revisions that keeps the latest publication
- [x] Optimistic concurrency: refuse a save over a newer version
- [x] Approval step before publication
- [x] Soft delete (trash) with restore, in the panel and the API (ADR 0078)
- [ ] Retention period for the trash
- [x] Audit log of who changed what (roles, accounts, grants, field rules, tokens, failed and rate-limited sign-ins; read at GET /api/v1/audit)
- [x] Signed preview URLs so a separate frontend can show drafts
- [x] Open a draft in the consumer site from the editor (ADR 0058)
- [x] Compare revisions
- [x] Show where a record or file is used
- [x] Recent changes on the dashboard
- [x] Navigation menus managed as content (a `menu` field: one tree of links to records or addresses; ADR 0077)

- [x] Scheduled publication and expiry of a pinned draft revision with `schedule_version` (ADR 0046 domain rules, ADR 0073 execution): atomic due index in memory/SQLite/DynamoDB without Scan, repository CAS so overlapping workers apply once, expiry-wins after downtime, approval digest re-check with `failure` recorded for review, shared post-commit snapshot delta and webhook seam; EventBridge `rate(1 minute)` worker on Lambda and 5 s ticker (plus start-up run) locally, `umlaut worker schedules` CLI, Schedule page in panel and OpenAPI `PUT`/`DELETE` `/schedule`

## 6. Access and administration

- [x] Persisted user accounts with a disabled state (with an admin screen)
- [x] Built-in roles: admin, editor, viewer (defaults as in the reference)
- [x] Custom roles, created without code changes
- [x] Permissions per role, per content type: create, read, update, delete, publish (none and all)
- [x] Own scope: records keep their creator; lists, reads and changes are limited to them
- [ ] Record-level scope per action: none, own records, all records (tracked open work, needs ADR)
- [x] Field-level permissions: editable, read-only, hidden
- [ ] Collection-level permissions (clarify scope against per-type grants above)
- [x] Admin sessions in cookies with CSRF protection
- [x] Personal API tokens, revocable, stored as hashes (REST checks each route)
- [x] Argon2id password hashes with parameters stored per hash
- [x] Sign-in rate limit: 10 failures per 15 minutes per address and per login, same as the reference
- [x] Forwarded client address believed only from configured proxies
- [x] Last active administrator cannot be disabled or demoted
- [x] Password reset by e-mail — sent synchronously before HTTP response with a 500 ms minimum timing floor so Lambda freeze cannot drop it (`umlaut-02c` fixed, ADR 0072)
- [x] Two-factor sign-in with a one-time code
- [x] Optional single sign-on through OpenID Connect, with local break-glass login
- [x] Command-line tools: reset an admin password (`umlaut admin reset-password --password-stdin`)
- [x] Create the first admin (through the serve environment, UMLAUT_ADMIN_USERNAME and UMLAUT_ADMIN_PASSWORD)
- [ ] Command-line tools: start a new project
- [x] Admin interface: forms generated from the model, navigation per collection, list views
- [ ] Access policy for automated agents

## 7. Delivery

- [x] REST API: lists, reads, writes and publish
- [ ] Published OpenAPI 3.1 description, with generated client types
- [ ] Relation expansion in REST
- [x] Errors in the problem-detail format (RFC 9457) with field paths
- [ ] Sane API defaults and RFC 3339 timestamps everywhere
- [x] Declared access patterns for list reads, replacing free filter and sort (ADR 0052)
- [x] JSON Merge Patch partial updates via `PATCH /api/v1/{type}/{id}` (RFC 7396, ADR 0076; full-replacement `PUT` deprecated during the ADR 0022 window)
- [ ] Public content queries with a shared typed interface
- [ ] Query public content by inverse reference
- [x] Public lookup by slug: `GET /api/v1/{type}/by-slug/{slug}`, with the old slug found until the next publish (ADR 0038)
- [x] Static `llms.txt` and Markdown output generated with the public snapshot

## 8. Integrations and operations

- [x] Storage backends: SQLite (default local) and DynamoDB (AWS-first serverless, ADR 0051)
- [x] Optional object storage for media (S3)
- [ ] Deployable AWS serverless runtime (Lambda/IaC) wiring DynamoDB, S3 media, and snapshot publishing (templates written, never deployed)
- [x] Move in-memory OIDC flow state and sign-in rate limits out of process RAM for multi-instance Lambda
- [ ] Measure DynamoDB RCU/WCU on real AWS before adding any in-memory TTL cache (ADR 0052, ADR 0053)
- [ ] Optional Git-backed content layer
- [ ] Backup and restore
- [ ] Single executable; standalone default deployment; container image
- [ ] Configuration through environment variables, with safe defaults
- [x] Outbound e-mail
- [ ] Measured performance targets
- [x] Health endpoint
- [x] Documentation site with decision records

- [x] Second factor (TOTP) for administrators: enrol, verify, recovery codes
- [x] Sign-in through an external OpenID Connect provider, mapped to local roles

- [x] Public forms declared in a file, validated, with an inbox, CSV export and e-mail notification (ADR 0059)
- [ ] Webhook on a form submission

- [x] Change-notification webhooks on public-change events only (ADR 0074): config YAML with JSON Schema (`contracts/webhooks.schema.json`), HMAC `X-Umlaut-Signature` and monotonic `version`, SQS handoff before HTTP return and separate non-LWA worker Lambda with DLQ on AWS, bounded in-process worker pool locally, 100-row redacted history at `/admin/webhooks` (no URLs/bodies/secrets, no replay).
- [x] Public media on the static snapshot plane (ADR 0069): published preset WebP variants and originals materialised into versioned `media/<id>/<version>/...` keys in the public snapshot bucket/dir, `assets` map in record JSON (JSON Schema + golden), public URLs in rich-text `html` (`WithMediaURL`) and `UMLAUT_SNAPSHOT_PUBLIC_URL` base URL config; unpublished/trashed media never published publicly, superseded versions cleaned on full `media` sync
- [x] Lambda edge protection, Secrets Manager and SES v2 mail (ADR 0072): CloudFront + WAF in front of Function URL with origin secret check (403 for direct calls), secrets in Secrets Manager with dynamic references, OIDC env wired in template, public forms opt-in on Lambda (`EnablePublicForms` + `FormsOrigins`), SES v2 mailer selected by `UMLAUT_SES_REGION`; `lambda.yaml` passes `cfn-lint` 1.64.0 (templates not yet deployed to a real AWS account)

## 9. Quality

- [x] Shared contract tests for every storage backend (memory, SQLite, and DynamoDB against LocalStack in the CI `localstack` job), for content, identity and forms
- [x] Race detector in the gate
- [ ] Shuffled test order in the gate (the task exists; not yet part of `check`)
- [x] Vulnerability scan in the gate
- [x] Browser tests for the main editorial flows in CI against SQLite (Playwright `playwright` job: auth, CRUD/publish/trash, title search, relations/drawers, media, concurrent-editor conflict, approval, editor block page with image and relation, translations, 390 px layout)
- [ ] Fuzzing for parsers and input handling

## Conditional (ADR 0053 — require a separate ADR before implementation)

These items are intentionally kept out of the active checklist until a concrete requirement
triggers their own ADR:

- MCP server and AI assistant draft actions: revisit after rich text, the snapshot contract, and the AWS runtime stabilise.
