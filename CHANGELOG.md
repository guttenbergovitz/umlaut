# Changelog

## Unreleased

- **Schedule page:** choose the date and time instead of typing a timestamp. Times are still UTC.
- **Clearer admin pages:** a singleton without a title is called by its type's name instead of its id; Users and Roles
  start with the list; the roles table fits its page; every administration page has a heading; dates look the same
  everywhere; **Discard changes** shows only when there are changes to discard.
- **Easier to read and to use on a phone:** text contrast meets WCAG AA on the pages reviewed, the smallest text is
  larger, iOS no longer zooms in on a field, and the bar with **Save** no longer covers the end of the menu.
- Fixed: a long title could make a generated slug longer than its `max_length`, and the record was refused. The slug is
  now cut between words. One typed by hand is still refused.
- Fixed: the drawer that edits a related record had no styling, and its fields had no name for a screen reader when the
  page behind it had fields of the same name.
- Fixed: the Trash page did not mark its content type in the menu.

## v0.57.0

- **Read-only fields in the model:** `read_only: true` shows a field that nobody can change in the panel, for values
  that an import or another system writes through the API. An older release refuses a model that uses it.
- The record form says which fields cannot be edited when JavaScript is off. Saving there keeps their values (ADR 0081).

## v0.56.2

- Fixed: the AWS template sent the visitor's `Host` header to the Lambda Function URL, which expects its own domain, so
  the panel could not be expected to open through CloudFront. Not yet checked on a real AWS account.

## v0.56.1

- Fixed: the permissions page of the built-in roles showed "none" instead of their default rights, and saving it took
  those rights away. If you have saved that page for `editor` or `viewer`, open it again and check each action.

## v0.56.0

- **Content used on many pages:** a call to action or a notice is a record of its own, chosen in a block. The model
  guide shows how to declare it and the site guide has the function that reads it. The model format is unchanged
  (ADR 0079).
- The panel marks a chosen record that visitors cannot see with "Not public", in every relation.
- Fixed: the local demo stopped filling itself halfway, at the main menu.

## v0.55.0

- **Breaking: `DELETE` in the API moves a record to the trash.** It used to erase the record. A script that must erase
  data now calls `DELETE` and then `POST /api/v1/{type}/{id}/purge`. A singleton is still removed for good (ADR 0078).
- **Trash in the API:** `GET /api/v1/{type}/trash` lists trashed records and `POST /api/v1/{type}/{id}/restore` brings
  one back as a draft. The webhook for a published record removed with `DELETE` now has the reason `trashed`.
- Changed: a trashed record is no longer returned by its ID to signed-in callers.
- Fixed: a record could be restored from the trash with a slug that another record still had on the public site.

## v0.54.0

- **Lookup by slug:** `GET /api/v1/{type}/by-slug/{slug}` returns the published record with that slug, without a
  token and with an optional `locale`. After a slug change the old one works until the record is published again, and
  until then no other record can take it. Records that already share a published slug are listed at start-up; one of
  them is found by it.

## v0.53.0

- **Navigation menus:** a `menu` field holds a site menu as a tree of links to records or addresses, with labels in
  each language. The panel moves items with buttons, by keyboard and on a phone. A linked record cannot be deleted, and
  the site guide has the function that turns a menu into links (ADR 0077). An older release refuses a model that uses
  the field.
- Fixed: the only record of a singleton could not be created in the panel, because its form redirected to itself.

## v0.52.0

- **Scheduled publication:** a record can be published and taken down at a set time (UTC), from its Schedule page or
  the API. The draft saved when it was scheduled is the one published; later edits stay a draft.
- **Change webhooks:** a signed message is sent when a record is published, unpublished or removed. Receivers are
  listed in a YAML file (`--webhooks`), and Webhooks in the panel shows the last deliveries.
- **Public images:** publishing writes the images a record uses, and their variants, to the public copy. The record's
  JSON lists their addresses in `assets`, and rich text is also given as ready HTML in `html`.
- **Faster publishing:** only the changed record is written to the public copy. When that fails, the record stays
  published, the API answers `public_copy_pending: true`, and the write is retried on its own.
- **API:** `PATCH` changes only the fields it is sent. `PUT`, which replaces the whole record, still works but is
  deprecated. A version conflict (412) has its own problem type, `precondition-failed`.
- The panel publishes, discards and restores only the draft the editor has seen.
- The session cookie is `Secure` behind a trusted proxy that serves HTTPS.
- DynamoDB: a breaking model change stops the start, as on SQLite; addresses are claimed in the same transaction as
  the record; records are read consistently, which doubles the read units of a single record.
- `umlaut schema apply`, `umlaut schema reconcile` and `umlaut worker schedules` do that work without a server.
- AWS templates: CloudFront with a firewall in front of the panel, secrets in Secrets Manager, OpenID Connect
  settings, mail through SES, and public forms only when turned on. They have not run on a real AWS account, and the
  panel's CloudFront settings need a change first (see `deploy/README.md`).

Upgrading:

- SQLite databases gain tables at start.
- On DynamoDB run `umlaut schema apply` before starting this version: it adds the table for schedules. The server on
  Lambda may no longer create tables.
- On AWS update the public snapshot stack before the admin stack: its writer policy now also allows reading.

## v0.51.0

- A form's page shows what the form asks for and how it is configured; Schema shows each type as its file writes it.
- Types and forms without a `name` are shown with a capital letter, everywhere the same; the dashboard no longer
  offers **New** for a singleton. The local demo has its home page as a singleton.
- On a phone the menu has a menu icon and takes the screen while open.
- The users list only lists; e-mail, role, password, access and tokens are on the account's own page.
- The links under the publishing buttons read as a menu, with icons.

## v0.50.0

- The publishing column of a record can be closed, and stays closed until opened again.
- A page section moves with **↑** and **↓** in its header, folded or not.
- A record page has **API JSON**: what the API answers for the record, as the draft you get and as the public gets it.
- The sidebar lists collections and singletons apart, shows each type by its `name`, and gives types and pages their
  own icons; a collection can choose one with `icon:`.
- Users has its form and its list apart; Schema shows types by their names and fields in the written order.
- Pages under Administration and My account have room around their forms again.
- Rich text: **↑** and **↓** move the block the cursor is in; video and map have their own buttons; links, videos,
  maps and image texts are asked for in a dialog instead of the browser's prompt.

## v0.49.0

- A content type can ask for approval (`workflow: approval`): someone else approves the draft before it can be
  published. There is a new `approve` right, and the dashboard lists what waits.

## v0.48.0

- Neighbouring fields that name the same `section` share a box in the editor that can be folded.

## v0.47.0

- A `video` field type holds one YouTube or Vimeo video, on its own or inside groups and page sections.

## v0.46.0

- Rich text takes a Google Maps or OpenStreetMap address as a map, next to YouTube and Vimeo videos. The link is
  only read; no map provider is asked.
- Inserting a video, image or table right after another keeps both; the new one replaced the first before.

## v0.45.3

- An address generated by the server keeps accented letters as their plain forms ("Łódź" gives "lodz"), as the panel
  already did. Stored addresses stay as they are.

## v0.45.2

- The local demo has its own content model covering the whole editor, and starts with sample records.

## v0.45.1

- The Lambda template passes on the mail, preview, forms and token settings, and the build can pack the forms and
  image preset files. The form submission limit is shared between instances.

## v0.45.0

- The dashboard lists the latest changes. Records gain the time and author of their last save; SQLite databases gain
  two columns at start, and records not saved since are not listed.

## v0.44.0

- A record's history says who saved each version. SQLite databases gain a column at start; older versions show no
  name.

## v0.43.0

- `image` and `file` fields take `accept`, a list of formats, and `max_items` when they are `multiple`.

## v0.42.0

- A `select` option can have a label shown in the panel, and a multiple select a `max_items` limit.

## v0.41.0

- Fields take a `default` for new records, and `number` and `integer` take `min` and `max`.

## v0.40.0

- A `table` field type holds one table, with a header placement, size limits, an optional caption and links in
  cells when the model allows them.

## v0.39.0

- Records are found by any part of their title in lists, pickers and the command palette. The public API has no
  search, as before.

## v0.38.0

- Rich text holds YouTube and Vimeo videos. The server asks the provider once for the title and picture;
  no provider HTML is stored, and no player is loaded in the editor.

## v0.37.0

- Rich text holds tables, with header rows and columns and a caption. Merged cells are not offered.

## v0.36.1

- **Fixed:** saving in the panel silently replaced a change another person had saved after the form was
  opened. The save is now refused, what was typed stays in the form, and saving again replaces on purpose.

## v0.36.0

- A group may hold one set of fields instead of a list: leave out `repeatable`.
- A top-level field may name a `tab`; the record editor then shows tabs, marking those with errors.

## v0.35.2

- **Fixed:** `hidden: true` on a field inside a group or block now keeps it off the form. Its value is kept
  when the record is saved.

## v0.35.1

- **Fixed:** on a phone a field that took the focus could end up under the fixed Save bar.

## v0.35.0

- A list of chosen records or pictures is a list of rows that can be searched by name, moved and removed,
  and keeps that order. The multi-select box and its Search button are gone.

## v0.34.1

- **Fixed:** the Users page offered no built-in roles, so an administrator, editor or viewer could not be
  chosen there. A new account is now preselected as editor.
- **Fixed:** on a published record, adding, removing, moving or duplicating a section left Save disabled, so
  the change was lost on leaving. The same happened after a refused save.

## v0.34.0

- A refused field inside a section shows its message there, the section opens and names the number of errors,
  and the list at the top links to each field. Required fields are marked. A section now reports every failing
  field, not only the first.

## v0.33.0

- Page sections are added by type in one step, fold to a line naming them and can be duplicated. The type
  selector with its "Change block" button is gone: a section keeps the type it was added with.

## v0.32.1

- A record or picture chosen inside a section shows its name, not its ID.

## v0.32.0

- Groups and blocks may hold `image`, `file` and `relation` fields (ADR 0060). They are checked, counted as
  uses and protected from deletion like top-level references, and the panel offers pickers for them.
- **Stricter:** an image in rich text must now name an existing image in the media library, and restoring a
  revision is refused when it names a record that no longer exists.

## v0.31.1

- Inside blocks and groups the panel shows labels and help, in the order the model writes them; blocks,
  image, file and relation fields show their labels too. A new block entry starts as the first block written,
  not the first by name.

## v0.31.0

- Forms work on DynamoDB. Submissions are kept in the identity table.
- `task demo:up` runs umlaut in containers on LocalStack with a mail catcher; `task demo:prune` removes it,
  and `task local:prune` also removes the development LocalStack and its data.

## v0.30.0

- Umlaut has its own signet in the panel, the favicon, the documentation site and the README, in the
  colours of each theme.

## v0.29.0

- Password reset by e-mail (ADR 0048). Set `UMLAUT_SMTP_URL`, `UMLAUT_SMTP_FROM` and
  `UMLAUT_PUBLIC_BASE_URL` to turn it on. The link works once for 30 minutes, the answer never says whether
  an account exists, and a reset ends the account's sessions and API tokens. `password-reset` is now a
  reserved collection name.

## v0.28.0

- A form can mail each submission: list addresses in `notify` and set `UMLAUT_SMTP_URL` and
  `UMLAUT_SMTP_FROM`. Mail leaves the machine only over TLS, goes only to the declared addresses, and a
  failed delivery loses nothing because the submission is stored first.

## v0.27.0

- The panel has an inbox for each form: read submissions, mark them read or unread, delete them and export
  CSV. Only administrators see it until a role is granted the form; reading content does not give access.
  Changes and exports are written to the audit log, and exported text cannot run as a spreadsheet formula.

## v0.26.0

- Forms: declare them in a YAML file (`--forms`, `UMLAUT_FORMS_PATH`) and a site can post submissions to
  `/api/v1/forms/{key}/submissions`. They are validated like content, limited per address, protected by a
  honeypot, stored apart from content and removed after `retention_days`. Browsers may submit only from
  `UMLAUT_FORMS_ORIGINS`. There is no inbox or e-mail yet. SQLite or memory only.

## v0.25.0

- A term of a hierarchical taxonomy is named by its path (`Sport › News`) in pickers, in the option API and
  in its list, and pickers sort by it.
- `hierarchical: true` adds the `parent` field by itself. A written `parent` still works.

## v0.24.1

- **Delete** in the panel now moves a record to the trash, from the editor and from a list, and each list
  links to its trash, where a record is restored or removed for good. Before, the panel removed records
  permanently and nothing led to the trash. A singleton is still deleted outright.
- A trashed record is left out of lists, counts and pickers, cannot be referred to, and can only be
  restored or removed. The trash list no longer shows fields hidden from the viewer's role.

## v0.24.0

- New field types `integer`, `email` and `url`, and `multiple: true` on a `select`. Each is checked on write
  and has its own input. A `url` accepts only `http` and `https` addresses. A multiple select cannot be used
  in an access pattern or a label.

## v0.23.0

- **Used in** on a record lists the records that refer to it, so you can see why it cannot be deleted before
  trying. Records you may not read are only mentioned.
- Fixed: a record or file could be deleted while the public site or a translation still showed it, once the
  draft no longer named it. Such uses now refuse the delete.

## v0.22.0

- The revisions page shows, for each version, which fields differ from the current draft and the value then
  and now, translations included. Hidden fields stay hidden.

## v0.21.2

- Fixed: the panel's own fonts were missing and it fell back to system fonts.
- On a phone the header takes one row instead of a quarter of the screen. On a tablet the editor uses one
  column, with the publishing controls above the content.
- The media library's create button says **Upload file**.

## v0.21.1

- Fixed: publishing from the record editor now saves what is on screen first; edits not yet saved were left
  out. A published record offers **Publish changes** as soon as a field changes.

## v0.21.0

The editorial screens at reference quality: the record editor and list follow the content model and work
from a phone to a wide screen. Adds `placement: sidebar` to the content model.

- The record list shows title, status (including unpublished changes) and when a record was last published
  instead of its ID. Bulk actions appear once rows are selected, and rows stack into cards on a phone.
- The record editor shows fields in the order the content model writes them. `placement: sidebar` puts a
  field beside the form, and the search engine fields fold into their own section.
- Saving and publishing sit together and mark unsaved changes; leaving with unsaved changes asks first, and
  `⌘S` saves. On a phone they stay at the bottom of the screen and the menu starts closed.

## v0.20.0

The first wave of the editorial surface (ADR 0055): translations, upload and images from the record form,
preview in the consumer site, and a tidied editor. Fixes discard after a second publish.

- **Preview draft** can open your site: set `preview_url` on a type, or `UMLAUT_PREVIEW_URL` (ADR 0058).
  The draft preview route takes `?locale=`, and the link also appears for published records with unpublished
  changes.
- The record editor uses the layout of the vendored stylesheet: the form beside a publishing card, and a
  styled rich text toolbar that marks the active formatting.
- The rich text toolbar has an **Image** button: pick or upload a picture, give it alternative text and a
  caption. The drawer offers only images here and for image fields.
- Image and file fields have an Upload button that opens a drawer to upload or pick a file without
  leaving the form (ADR 0057). Uploads are drafts; publishing a record offers to publish its draft files.
- Fixed: typing in a picker did not filter by name.
- The panel can edit translations: a record of a type translated field by field links to a form per
  locale, with the original text beside each field. Choices, structured fields, references and slugs
  are not translated in the panel.
- A published record with saved changes now offers "Publish changes"; before, the panel could only
  unpublish it.
- Fixed: discard after publishing a record a second time went back to the first published version.
- Translations can be written through the API: `GET` and `PUT /api/v1/{type}/{id}/translations/{locale}`,
  for types translated field by field. Slugs cannot be translated yet.
- Translations now follow the record's lifecycle (ADR 0056). A public read sees them as they were at the last
  publish, and revisions keep them, so restore and discard bring them back. SQLite gets two new columns on start.

## v0.19.0

Adds a Lambda deployment of the admin plane, closes a way around the sign-in limit behind a reverse
proxy, and makes the server write the per-locale snapshot.

### Added

- `deploy/lambda.yaml` and `task build:lambda`: the server on Lambda behind a function URL, with the
  identity table (TTL on), a media bucket and least-privilege rights. See `deploy/README.md`.
- `serve --skip-startup-sync`, for hosts that start often.

### Fixed

- `serve` now writes the per-locale snapshot objects of localised collections. They were announced in
  v0.15.0 but never enabled.
- The client address behind a trusted proxy is now the last untrusted entry of `X-Forwarded-For`. The
  first entry, used before, can be sent by the client to escape the sign-in limit.

## v0.18.0

Adds a CloudFormation template for the public snapshot path and moves the state that several server
instances must share out of process memory on DynamoDB.

### Added

- `deploy/public-snapshot.yaml`: CloudFormation template for the public path, a private S3 bucket
  behind CloudFront with origin access control, and a writer policy for the server.

### Changed

- On `--dynamodb-prefix`, failed sign-in limits are shared by all instances, and content writes take
  one lock kept in the identity table (ADR 0054). A write that cannot get it answers 409.
- Sign-in and bearer requests are refused with 500 when the limit store cannot be reached.
- `internal/snapshot`: objects written to S3 carry `Cache-Control: public, max-age=60`.

### Fixed

- `internal/snapshot`: `.md` records and `llms.txt` on S3 are no longer labelled `application/json`.

## v0.17.0

Adds signed draft preview endpoints in the REST API and a "Preview draft" link in the admin editor.
Previews stay off until `UMLAUT_PREVIEW_SECRET` is set.

### Added

- `internal/httpapi`: `POST /api/v1/{type}/{id}/preview-token` issues a token that lets a separate
  frontend read the draft of one record for one hour. It needs read rights on the record.
- `internal/httpapi`: `GET /api/v1/{type}/{id}/preview?token=` serves that draft as a public reader
  sees it, with `Cache-Control: no-store`.
- `internal/admin`: a "Preview draft" link on the editor of a draft record, shown only when
  `UMLAUT_PREVIEW_SECRET` is set.
- `UMLAUT_PREVIEW_SECRET`: key, at least 32 bytes, that signs preview tokens (see the configuration
  reference).

## v0.16.0

Adds account e-mail editing on the admin Users page, a server-rendered SEO snippet preview in the
record editor, and HMAC-SHA256 signed preview tokens (`internal/preview`).

### Added

- `internal/admin`: `POST /admin/users/{id}/email` and an inline e-mail form on the Users page so
  administrators can manage SSO linking addresses without using the CLI.
- `internal/admin`: server-rendered SEO snippet preview card above the editor form for collections
  with `seo: true` (falling back to `title` and `/<slug>`, with a `noindex` badge).
- `internal/preview`: HMAC-SHA256 `Sign`/`Verify` helpers for short-lived draft preview tokens
  (minimum 32-byte secret, constant-time verification, expiry checks).

## v0.15.0

Adds RFC 8288 `Link` pagination headers, the admin Trash view, REST `?locale=` reads with
`Content-Language`, and localised snapshot output.

### Added

- `internal/httpapi`: paginated `GET /api/v1/{type}` responses now emit RFC 8288
  `Link: <…>; rel="next"` headers while preserving query parameters.
- `internal/admin`: Trash view (`GET /admin/{type}/trash`), soft delete (`POST /admin/{type}/{id}/trash`),
  restore as draft (`POST /admin/{type}/{id}/untrash`), and permanent purge via `/delete`.
- `internal/httpapi`: `?locale=` query parameter on single-record and list reads using
  `content.ResolveLocale`, setting `Content-Language` and returning `404` when missing under
  `public_fallback: none`.
- `internal/snapshot`: `snapshot.WithModel(model)` emits `{type}/{locale}/{id}.json` and `.md`
  files for supported locales with available translations.
- `content.Service.Model()` getter.

## v0.14.0

Adds the localisation model, per-type policies, overlay resolver, and storage persistence across
memory, SQLite, and DynamoDB (ADR 0032, ADR 0033).

### Added

- Top-level `locales` configuration (`default`, `supported`, `fallbacks` with cycle detection),
  per-type `localisation` policies (`shared`, `fields`, `document`; editorial `fallback` default
  `chain`; `public_fallback` default `none`), and `localized: true` on fields in `fields` mode.
- `content.Record.Translations` overlays and `content.ResolveLocale` supporting overlay merge,
  document editions, and strict `public_fallback: none` behaviour.
- Persisted `Translations` across `MemoryRepository`, `sqlitestore` (idempotent `translations` column
  migration), and `dynamostore`.

## v0.13.0

Wires DynamoDB, S3 media storage, and DynamoDB-backed OIDC flow state into `umlaut serve`, and syncs
the parity checklist with recent releases (`63 / 112`, `56%`).

### Added

- `cmd/umlaut serve` flags `--dynamodb-prefix` (mutually exclusive with `--db`) and
  `--dynamodb-ensure-tables`, automatically wiring `oidc.WithFlowStore(dynamostore.NewFlowStore(...))`
  when DynamoDB mode is active.
- `UMLAUT_MEDIA_S3_BUCKET` and `UMLAUT_MEDIA_S3_PREFIX` environment variables to store media originals
  in S3 via `internal/media/s3store`.

### Changed

- Synced `documentation/product/parity.md`, generated roadmap pages, `site/data/progress.yaml`, and
  `README.md` to reflect shipped capabilities (`63 / 112`, `56%`).

## v0.12.0

Adds `richtext` inside `blocks` and `group` entries, `image` and `file` media reference fields, and
field-level editor metadata (`label`, `help`, `hidden`).

### Added

- `richtext` is now allowed inside `blocks` variants and `group` entries, and media delete blocker
  checks inspect `richtext.MediaIDs` inside nested `group` and `blocks` fields.
- `image` and `file` field types referencing the built-in `media` library (supporting `multiple: true`,
  reusing the relation picker in the admin panel, enforcing `image/` MIME types for `image` fields, and
  blocking deletion of referenced media records).
- Field editor metadata in YAML schema (`label`, `help`, `hidden`) with `DisplayLabel` fallback, rendered
  help text in the admin editor, and hidden fields excluded from form saves so stored values stay intact.

## v0.11.0

Adds publication timestamps, soft delete (`Trash`), static `llms.txt` and Markdown snapshot outputs, and
a `GET /healthz` endpoint.

### Added

- Publication timestamps (`FirstPublishedAt`, `LastPublishedAt`) and soft delete (`DeletedAt`, `Trash`,
  `RestoreFromTrash`, `ListTrash`) across `internal/content`, `MemoryRepository`, `sqlitestore` (with
  idempotent `addLifecycleColumns` migration), and `dynamostore`. Trashing unpublishes the record,
  releases its slug claims, and checks relation and `richtext` media blockers; restoring brings it back
  as a draft and re-claims its slugs.
- Static `llms.txt` and per-record `{type}/{id}.md` files generated alongside the published JSON snapshot
  (`internal/snapshot`), including publication timestamps in front matter and automatic removal on
  unpublish or delete.
- `GET /healthz` endpoint returning `{"status":"ok","version":"<version>"}` without touching auth or
  storage.

### Fixed

- `content.Service.takenSlugs` now skips trashed records so a slug released by `Trash` can be claimed by
  a new record immediately.

## v0.10.0

Lists read through declared access patterns (ADR 0052). This release also adds optional OpenID Connect
sign-in, rich text (`richtext`) with a TipTap 3 editor, the opt-in `seo: true` preset, durable auth-state
interfaces for multi-instance Lambda, and the AWS-first scope decision (ADR 0053).

### Changed

- Documentation: the home page, introduction, fit check, architecture, decisions and field types pages
  are polished in `en-GB` and aligned with ADRs 0051–0053. The guide is split into a user guide (editors
  and administrators) and a developer guide (content model and API). Old `/guide/` addresses redirect.
- Roadmap trimmed to the AWS-first scope (ADR 0053); out-of-scope reference-CMS items are removed from
  the active checklist and conditional integrations are separated (`49 / 112`, `43%`).
- **Breaking:** `GET /api/v1/{type}` takes `pattern=` and the equality fields of that pattern as query
  parameters. `sort`, `filter[…]` and `q` are refused with `400`, and so is a list with no pattern. `all` is
  every collection's implicit pattern, in ID order.
- **Breaking:** a page holds 20 records by default (it was 50); the maximum stays 100 and can be set per
  collection with `list.max_page_size`.
- **Breaking:** `GET /api/v1/{type}/options` takes `pattern=` and `id=`; the text match on `q` is removed.
- The admin list shows the collection's access patterns instead of free sort and search. The palette finds a
  record by its ID, and a relation picker offers the first 50 records in ID order and finds one by ID.

### Added

- Structured `richtext` field (ADR 0030, ADR 0031): strict ProseMirror JSON validator, safe HTML renderer,
  `image` block nodes with `MediaIDs` deletion protection, schema integration, and a lean self-hosted
  TipTap 3 editor bundle (`internal/ui/assets/richtext.js`, no tables or embeds) mounted in the admin editor.
- Opt-in `seo: true` preset on collections (expanding `seo_title`, `seo_description`, `seo_canonical`, and
  `seo_noindex` with collision checks).
- Externalised auth-state seams for multi-instance Lambda: `oidc.FlowStore` with `oidc.WithFlowStore`,
  `identity.RateLimitStore`, and DynamoDB adapters (`dynamostore.FlowStore`, `dynamostore.RateLimitStore`)
  inside the existing identity table with TTL attributes.
- ADR 0053 documenting the AWS-first scope trim (in-scope, out-of-scope, and conditional groups) and the
  decision not to embed `bbolt` in front of DynamoDB.
- Public snapshot: publishing, unpublishing or deleting writes the public copy of published records to a
  directory (`serve --snapshot-dir`) or an S3 bucket (`serve --snapshot-s3`): one JSON object per record,
  an index per type, and a manifest. Failed writes are reported and retried by publishing again.
- DynamoDB store: records, singletons, revisions and identity, tested against LocalStack. Not yet a
  deployable backend.
- S3 store for original media files (`internal/media/s3store`), tested against LocalStack.
- SQLite answers a pattern read from an index on the declared fields, created at start for each pattern
  of the model and dropped when the model no longer declares it. Pages are keyset pages, so a read does not
  load the whole type. Picker lookups use the same indexes.
- `access_patterns` and `list` in the content model: up to three patterns per collection, each an equality
  filter or a single sort on indexable fields, and the page size and shown fields of a list.
- Optional single sign-on through OpenID Connect (ADR 0047): authorisation code with PKCE, server-side state
  and nonce, verified ID tokens, and linking by a verified e-mail address. Configured with the
  `UMLAUT_OIDC_*` variables; the password sign-in stays available. Auto-provisioning is off by default and
  never creates an administrator. Set addresses with `umlaut admin set-email`.

### Fixed

- `dynamostore`: `waitTable` now uses a `time.Timer` and selects on `ctx.Done()` so cancellation returns
  promptly instead of sleeping.
- `oidc`: `Provider.ensure` no longer holds `p.mu` while executing the discovery HTTP call.
- `cmd/umlaut`: simplified deferred cleanup in `buildApp` and moved the `buildServer` doc comment directly
  above its declaration.
- Slug claims are stored with their record in one transaction. Before, a record was written and then its claims,
  so two writers could briefly both hold a record with the same slug, and a crash between the two left a record
  without its claims. A refused claim now leaves no record and no change behind. The claims are checked by the
  shared contract suite on every backend, and the DynamoDB update writes claims first (not one transaction).

## v0.9.0

Signed-in users can set up a second factor from the account page. It needs `UMLAUT_TOTP_KEY`.

### Added

- Account page: set up a second factor. The key is shown once, a code from the app confirms it, and recovery
  codes are shown once. The panel needs `UMLAUT_TOTP_KEY`; without it set-up is refused (ADR 0048).

## v0.8.0

Accounts can require a second factor at sign-in. Guessed bearer tokens are rate limited, and two media bugs are fixed: PDFs were not served, and deleting a record left its original file on disk.

### Added

- Second factor for accounts that set one up (opt-in, ADR 0048). TOTP codes and single-use recovery codes are
  checked after the password, on the admin sign-in and on `POST /api/v1/admin/session` and token issue.
  Secrets are sealed under `UMLAUT_TOTP_KEY`. Enrolment has no screen yet; it is available in the identity
  service (`y57.10`, `tdt.6`).

### Fixed

- Deleting a media record removes its original file as well as its cached presets. Before, the original stayed on disk (`4vp`).
- A published PDF is served at its public URL. The extension check rejected every PDF, so the public and admin
  routes answered 404 (`2cy`).
- Wrong bearer tokens are limited per client address, with the same limit as failed sign-ins. A guessing run gets `429`
  with `Retry-After` before the token is checked (`ffr`). Token issuing was already limited by its password check.

## v0.7.0

Writes can be pinned to the draft revision, slugs are unique in storage, and the schema gate covers every
breaking change it can see. A start that fails no longer changes the stored model baseline.

### Added

- Records carry their draft revision as an ETag. A write can send `If-Match` with it; if the draft has moved on,
  the write is refused with `412` and nothing changes (ADR 0040, `j5p`). Update, publish, unpublish, discard and
  restore accept it. A malformed `If-Match` is a `400`.

### Changed

- The schema gate also refuses, without `--accept-schema-change`: a relation whose target or filter changes,
  a single value that becomes a list (or the reverse), a list that becomes repeatable (or the reverse), a tighter
  `max_items`, a collection that becomes a singleton, a removed block type, and a new required field inside a
  group or block (`875`).

### Fixed

- The model baseline is saved only once the server is built. A start that fails keeps the old baseline, so the
  next start still sees the change (`875`).
- Slug values are unique in storage. A `slug_claims` table holds one row per value, so two processes on one
  database cannot both keep a slug (ADR 0039, `10w`). A create that loses the race is removed again.
- At start-up the server claims the slugs of existing records. Records that already share a slug are logged
  and keep no claim on it until an editor changes it.

## v0.6.0

Editors now see each change in the draft until they publish it, uploads are drafts, and records in
every response leave out the fields the caller's role may not see.

### Breaking changes

- Uploads are drafts. A new media item is not public until it is published, so its original and presets
  return 404 until then (ADR 0050). Existing items are not changed.
- `UMLAUT_ADMIN_TOKEN` must be at least 32 characters, or the server refuses to start. Unset still
  disables writes.

### Fixed

- A hidden field is left out of every response that carries a record: create, update, publish, unpublish,
  restore, discard and the revision history, as it already was for reads and options.
- An upload or a crop is refused from the image header when it declares more than 25 million pixels (or
  no size), before the image is decoded in full. Existing originals are not changed.
- Publish, unpublish, restore and discard run under the write lock, so a concurrent write is no longer lost
  between their read and their write.
- CI: the task installer authenticates against the GitHub API, and govulncheck is pinned to v1.11.0 for
  Go 1.27 code.

## v0.5.1

Licence and a notice in the media editor. No API changes.

### Added

- MIT licence file, the same licence as gorklet (`LICENSE`). The site footer already named it.

### Changed

- The media preview says that a change to the crop or focal point reaches the public image when the
  item is published (`79cea0f`).

## v0.5.0

Public readers now see the version published last. An edit changes the draft only, so a change
does not reach the public site until the record is published again. Clients and sites that expected
edits to show at once must publish after editing.

### Breaking changes

- Public reads, lists and options show the live version: the data at the last publish. Unpublish
  clears it. Databases written before this release get the live version backfilled from their
  published rows on start (`12aed19`, ADR 0050).
- A focal point or crop change to a published image reaches the public derivatives when the image
  is published again (`12aed19`).

### Added

- `GET /api/v1/{type}/schema`: the JSON Schema 2020-12 of a type's data. Objects are closed, and
  fields hidden from the caller are left out (`e5ab851`, ADR 0021).
- Deprecation and Sunset headers for routes marked deprecated, and `deprecated: true` on the matching
  OpenAPI operation. No route is deprecated yet (`ecf0e6b`, ADR 0022).
- Continuous integration: the quality gate (`task check`) runs on pushes and pull requests to
  `develop` and `main` (`955202b`).
- Decision records: ADR 0049 (API standards alignment) and ADR 0050 (published snapshot).
- Roadmap pages generated from the parity list, with a status table (`ddb7c0c`, `ea0af54`).

### Documentation

- Documentation site: localisation pages, field reference, API endpoint reference, testing and
  releasing pages, and a fuller home page (`9b294d8`, `2c54d4c`).
- Decision records 0030 to 0050 and the architecture overview (`051ca7a`, `5fba41f`, `7f61964`,
  `e60ae23`, `07b68a6`, `a909f57`, `d210f5a`).
- Foreign references removed from the decision records (`c20e6c7`).

### Not yet

- Conditional requests (`ETag`, `If-Match`), `Link` paging headers and JSON Merge Patch for partial
  updates. Planned in ADR 0049.
- Writes that lock and check the version on publish, unpublish, restore and discard.

## v0.4.1

Documentation site: user and developer documentation in `site/`, built with Hugo and published to GitHub Pages. No code changes.

### Documentation

- Hugo documentation site with getting started, guide, reference and developer pages, and a decision index generated from the ADRs (`44ae313`)
- README points at the site; stale "media not built" entry removed (`44ae313`)

## v0.4.0

Admin panel reaches the parity list: media library with derivatives and a crop box, relation pickers and drawer editing, roles and permissions, users and audit, account tokens, dashboard, command palette and search. API answers errors as RFC 9457 problem details and is checked against its OpenAPI contract. Pre-1.0: the API and the content model may still change.

### Features

- media library grid, editor preview with focal point and crop controls, read-only file fields (`6e054a7`)
- serve media files to editors, drafts included (`402ed38`)
- focal point validation and non-destructive crop box (`2047faa`)
- named presets serve derivatives with stable URLs (`77b6f99`)
- upload media from the panel (`41efe11`)
- mount media originals and read upload settings (`ddb660f`)
- media library with uploads and original delivery (`68ee60b`)
- image variants built with the gorklet library (`5ecb707`)
- edit and create related records in the drawer (`a3d7e9c`, `bc34802`)
- filter relation choices by equality on the target (`e804b25`)
- answer errors as RFC 9457 problem details (`7785f8b`)
- options lookup and picker route for relation pickers (`d6071b5`, `52f3c8f`)
- relation pickers with search and inline creation (`b444209`, `2fd2e47`)
- edit groups and typed blocks on the record form (`723c197`)
- free-text search in list queries and the records list (`652c7ae`, `a94684a`)
- component catalogue page behind `UMLAUT_CATALOGUE` (`2346c1b`, `4ff2a45`)
- dashboard with counts per type, totals and a needs-attention list (`069bf77`, `d25e7d9`, `d09596b`, `ac1bcde`)
- read-only schema page (`d25e7d9`)
- command palette search (`f70f74f`)
- sign-in page intro, footer and username label (`68eff23`)
- roles page with per-type permission matrix (`ca77c65`)
- users page: create, role, status, password and tokens (`3d29064`, `e8a3398`)
- account page for own password and API tokens (`165141c`, `7639d4b`)
- audit log page for users with `users.manage` (`3daa48b`)
- bulk publish, unpublish and delete from the list (`c7568ef`)

### Fixes

- ignore blank filter fields and edit textarea fields (`c281d32`)
- keep a theme set by the server and add a textarea control (`14219c2`)

### Performance

- minimal password work factor in tests (`4cc84a4`)

### Documentation

- ADRs for image delivery, drawer editing, API standards, versioning and errors (`e997c91`, `8ff5704`, `9cea23c`)
- parity list updated as items land (`e7a574d`)

### Tests

- routes checked against the OpenAPI contract (`dee04a1`, `8e648e4`)
- vendored admin assets checked against the reference (`a900921`)
- browser tests for the admin flows and media controls (`7ab063c`)

## v0.3.0

Admin panel: singleton types, revision history and restore. README rewritten for the current commands and storage. Pre-1.0: the API and the content model may still change between minor versions.

### Features

- revision history and restore from the record page (`45e6843`)
- singleton types edit their one record (`2ec8dea`)

### Documentation

- point comments to decisions that exist in this repo (`db1939d`)
- describe the current commands, storage and admin panel (`2a15e34`)

## v0.2.0

Admin panel: publish, discard, delete and duplicate from the record page. Pre-1.0: the API and the content model may still change between minor versions.

### Features

- delete, discard and duplicate from the record page (`c23e3c5`)
- publish and unpublish from the record editor (`76967c6`)

## v0.1.0

First release. Pre-1.0: the API and the content model may still change between minor versions.

### Features

- record editor with validation and scope checks (`f38ab8c`)
- select, checkbox and read-only text fields (`ca1db4b`)
- records list with filters, sort and paging (`e042394`)
- list content types and fetch one definition (`59d11fa`)
- match reference admin markup, assets and sign-in page (`d9d9f65`)
- sign-in, sign-out and session for the admin panel (`41ea7a9`)
- admin UI kit with templ components (`63901bf`)
- record labels from a field or pattern (`824978d`)
- typed block fields (`4f2ad18`)
- group fields for ordered nested entries (`13d1d5a`)
- repeatable fields with max_items (`a4df051`)
- generate slugs from a source field (`4c4a445`)
- slugs unique per type (`f744102`)
- taxonomies, flat and hierarchical (`12b2392`)
- multiple relations (`a8da705`)
- relation fields and refused deletion of referenced records (`bcdccd0`)
- singleton types with at most one record (`b543228`)
- administrators list and revoke tokens (`d52d38e`)
- reset an admin password from the command line (`2ba2771`)
- browser sessions with CSRF protection (`9d83531`)
- record who changed what, and read it (`ffa45bb`)
- HTTP endpoints for accounts (`f43bc4d`)
- HTTP endpoints for custom roles (`74b2977`)
- field rules for hidden and read-only fields (`5290e26`)
- own scope with record ownership (`f6fbb7e`)
- custom roles and per-type grants, as in the reference (`187a15b`)
- limit failed sign-ins per address and per login (`b6ef63a`)
- start with user accounts and a first administrator (`25b3be6`)
- check permissions per route with personal tokens (`b634d18`)
- add the access service (`3a22dbf`)
- hash passwords with Argon2id (`d7da483`)
- persist users and API tokens in SQLite (`b79a242`)
- add the user and token repository contract (`5d049e8`)
- keep revision history with restore and discard (`9ddaffa`)
- refuse breaking model changes at start (`70a643a`)
- filter, sort and page record lists (`115822d`)
- add select, date, datetime and slug fields (`cd82ed2`)
- update and unpublish records (`12575f6`)
- --db keeps records in a SQLite file (`f2d8332`)
- SQLite record store behind the repository interface (`134c994`)
- REST content API with admin token and serve command (`1a0d0a6`)
- service and in-memory repository for records (`079de3e`)
- load the content model and validate records (`0a19c0f`)

### Fixes

- avoid shadowing err when listing revoked tokens (`5555bd8`)
- remove in-place list filter and sort problems stably (`855c692`)
- run golangci-lint at a pinned version instead of as a go.mod tool (`f1a3113`)

### Refactoring

- split the account interface by role (`d646cda`)
- split Load and visit names in order (`c45828a`)
- one pruning rule and a split list query (`e03336a`)
- one target loader and one error mapping (`680afcb`)
- share sign-in helpers between the API and the admin panel (`14fc413`)

### Tests

- enforce layer import rules (`939a5c1`)

### Documentation

- record ui kit decision 0018 (`5f6d50f`)
- add the admin gaps the panel depends on (`58d242f`)
- admin panel architecture with layered packages (`273f27e`)
- singletons, relations and the admin UI decision (`5730568`)
- slug generation stays open; format and uniqueness are done (`8e1141d`)
- relations accept multiple references (`25d5a11`)
- sessions with CSRF are served (`8216e8e`)
- account endpoints are served (`44bd8f8`)
- correct parity statuses and add items missing from the reference (`536e474`)
- accept users, roles and permissions (`0e1a9c6`)
- describe the content model with acceptance tests (`414175a`)
- describe the editorial workflow with acceptance tests (`8a806c9`)
- align the access decision with the required behaviour (`2fd8ec9`)
- describe required access behaviour with acceptance tests (`f3ee705`)
- replace the parity list with one line per feature (`3b24517`)
- propose users, roles and permissions (`515c2e0`)
- record why bbolt and DynamoDB are not the main store (`efda650`)
- state the storage reasoning in ADR 0009 without external references (`1e94f0d`)
- decide full parity as the product scope (`10ca132`)
- replace the go-idioms skill with the engineering policy (`1663efd`)
- add feature parity inventory and phase order (`1d23f8b`)
- propose multiple storage backends behind one contract (`0e649a4`)
- propose SQLite driver and record the driver spike (`1a6520c`)
- add OpenAPI contract, tested against the served routes (`d40c575`)
- expand the Go idioms skill with common mistakes and review rules (`97ecc2d`)
- add documentation structure, ADR process and first five decisions (`87717ab`)
- add Go idioms skill for agents (`bc273a1`)

### Chores

- scope the templ context exception to the admin package (`3a8f63e`)
- add a shuffled test task (`fa55501`)
- install golangci-lint globally at a pinned version (`e49be39`)
- add golangci-lint as a pinned tool and a lint gate (`5c3a5de`)
- bootstrap umlaut with Go module, quality gates and beads (`960b80e`)
