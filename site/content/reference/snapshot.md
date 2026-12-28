---
title: "Snapshot format"
description: "Published snapshot files: manifest with snapshot_version, indexes, record JSON and the rich-text html map."
weight: 60
---

<!-- Copied from documentation/reference/snapshot.md by task docs:generate. Edit the source instead. -->

The public snapshot is the set of published (`live`) records written as static files after publish,
unpublish, trash or hard delete (ADR 0050, ADR 0075). It is produced when `umlaut serve` runs with
`--snapshot-dir DIR` (local directory) or `--snapshot-s3 BUCKET` (S3 bucket). Machine-checked JSON Schemas
and golden example files live in [`contracts/snapshot/`](https://github.com/guttenbergovitz/umlaut/tree/main/contracts/snapshot)
and are verified against real publisher output by `internal/snapshot` tests.

## Object layout

```
manifest.json
llms.txt
<type>/
  index.json
  <id>.json
  <id>.md
  <locale>/                  # non-default locales with a resolved version (localisation mode != shared)
    <id>.json
    <id>.md
media/                       # built-in collection: published media records carry metadata in data
  index.json
  <id>.json
```

### `manifest.json`

Schema: `contracts/snapshot/manifest.schema.json`.

```json
{
  "snapshot_version": 1,
  "generated_at": "2026-12-28T12:00:00Z",
  "types": ["articles", "media", "pages"]
}
```

- `snapshot_version` — integer format version, currently `1` (`snapshot.SnapshotVersion`). Breaking
  format changes increment it through an ADR; consumers that do not know a field ignore unknown keys
  only where the consumer itself chooses to.
- `generated_at` — UTC RFC 3339 timestamp of the last sync.
- `types` — sorted, unique collection names with an `index.json` (includes built-in `media`).

### `<type>/index.json`

Schema: `contracts/snapshot/index.schema.json`.

```json
{ "type": "pages", "count": 1, "ids": ["01a1b2c3d4e5f60718293a4b5c6d7e8f"] }
```

`ids` lists currently published, non-trashed record IDs sorted **ascending by ID** (not by publish date or
label). Non-default locales do not get separate `index.json` files: read base IDs from `<type>/index.json`
and look for `<type>/<locale>/<id>.json` per locale. Empty types write `{"type":"…","count":0,"ids":[]}`.

### Record JSON (`<type>/<id>.json` and `<type>/<locale>/<id>.json`)

Schema: `contracts/snapshot/record.schema.json` (optional `locale` key appears only on locale objects).

```json
{
  "id": "01a1b2c3d4e5f60718293a4b5c6d7e8f",
  "type": "pages",
  "data": { "title": "Campaign" },
  "html": { "body": "<p>Safe body HTML</p>" }
}
```

- `data` — published field values (`live`). Unchanged by ADR 0075: block entries have `"type"` and that
  block's fields at the same object level; relations and media fields hold record IDs (lists of IDs when
  `multiple: true`); group values are objects. See
  [Build a site with umlaut](https://guttenbergovitz.github.io/umlaut/developer-guide/building-a-site/)
  for the full field-value table.
- `locale` — present only on `<type>/<locale>/<id>.json`. `data` is the resolved locale view (localised
  overlays merged according to the collection's `public_fallback` and model fallback chain). A locale
  object exists only when locale resolution succeeds for that locale.
- `html` — **optional** map of rich-text field path → sanitised HTML from `richtext.RenderHTML` (ADR 0075).
  Omitted when the object has no non-null rich-text values. Path convention:
  - top-level rich-text field `body` → key `"body"`;
  - single group `teaser` field `note` → `"teaser.note"`;
  - repeatable group item `i` field `txt` → `"items.<i>.txt"` (0-based array index);
  - block item `i` in `sections` with rich-text field `body` → `"sections.<i>.body"`;
  - locale objects carry `html` rendered from the resolved `data` for that locale.
- HTML from `RenderHTML` uses semantic tags without theme CSS (`p`, `h2`–`h4`, `ul`, `ol`, `li`, `blockquote`,
  `strong`, `em`, `a`, `table`, `caption`, `tr`, `th`/`td`, `figure`, `figcaption`) and escapes text and
  attribute values. Image nodes currently render `<img src="/media/<mediaId>/large.webp" ...>` using the
  default `RenderHTML` media URL resolver (public S3 media URLs follow ADR 0069). Embed nodes render a
  link/figure card (`<figure class="rich-embed" …>`), never provider scripts or player HTML.

## Text outputs and caching

- `<type>/<id>.md` — simple Markdown text rendition (YAML front matter with `id`, `type`,
  `first_published_at`, `last_published_at`, then `# <title>` and `**field:** value` lines). Intended for
  text/LLM consumption, not page layout.
- `llms.txt` — short index linking each `<type>/index.json`.
- S3 objects are written with `Cache-Control: public, max-age=60` and content types `application/json`,
  `text/markdown; charset=utf-8` (and `text/plain; charset=utf-8` for `llms.txt`). CloudFront and browsers
  may serve a previous copy for up to 60 seconds after a change; no CloudFront invalidation call is made.
- Media files themselves are **not** part of the snapshot today: public `/media/...` URLs are served by
  the running umlaut server (`Cache-Control: public, max-age=3600`) from published media records. Public
  media on S3/CloudFront is proposed in ADR 0069.

## Reconciliation and sync trigger

Without a configured snapshot sink (`--snapshot-dir` / `--snapshot-s3`) nothing is written. At start-up
`serve` runs a full public snapshot sync and slug-claim reconciliation unless `--skip-startup-sync` is
set (as on Lambda). `SyncPublic` rewrites all types from stored records and is also used by reconciliation.

## How objects are written (ADR 0070)

- **Publish, unpublish, trash, hard delete:** apply an incremental delta after the database transaction
  commits and after the content write lock is released. Only the affected record's `.json` and `.md`
  objects (plus non-default locale variants and removed translations), `<type>/index.json`,
  `manifest.json` and `llms.txt` are written — no bucket listing and no rewrite of other records.
- **Ordering and concurrency:** object writes carry a monotonic `snapshot-version` metadata value and
  run under S3 `If-Match` / `If-None-Match` conditions; a slower older write never overwrites or deletes
  an object already written at a higher version. `index.json` and `manifest.json` are updated with
  ETag compare-and-swap retries, so concurrent updates do not blindly overwrite one another. Before
  deleting a key the writer checks its stored `snapshot-version` and skips deletion if a newer version
  exists (S3 `DeleteObject` is not sent with `If-Match`, which non-versioned buckets reject with 501).
- **Retries and `public_copy_pending`:** pending sync markers (`public_sync_jobs` in SQLite, `syncjob`
  partition items in DynamoDB, in-memory map in the memory repository) are written in the same
  transaction as the record change and cleared only after S3 confirms the write. If public delivery
  fails after the database commit, the API still returns `200` with `published: true` and
  `public_copy_pending: true` (for unpublish/trash: `published: false` and `public_copy_pending: true`),
  and the marker is retried on the next publish of any record, on `Service.ReconcilePublic` (delta drain)
  or on `Service.SyncPublic` (full reconcile of all types). Hard delete attempts removal immediately
  and stores a tombstone job if that fails.
- **Format compatibility:** delta output is validated against the same JSON Schemas in
  `contracts/snapshot/` as full `Sync` output.
