# ADR 0069: Public media on the static snapshot plane

- **Status:** Accepted
- **Date:** 2026-12-28

This proposal follows ADR 0051 (static public plane) and ADR 0050 (published snapshot). It
takes effect only when the owner changes the status to `Accepted` (tracked in beads under
`umlaut-6ow`; implementation task `umlaut-ic8.2`). Evidence is recorded in
`documentation/research/0002-architecture-and-roadmap-review-2026-12-28.md`.

## Context

ADR 0051 promises that public visitors receive only static files — published snapshots and
media in S3 behind CloudFront — and never invoke Lambda or a database.

Today `internal/snapshot` writes only JSON records, Markdown records, per-type indexes,
`manifest.json` and `llms.txt`. Media originals live in a private bucket (`MediaBucket` in
`deploy/lambda.yaml` blocks public access) or on local disk, and `/media/{id}/...` plus
`/media/{id}/{preset}.{ext}` are served dynamically by the Go server (`internal/media`),
which generates derivatives on demand into a local cache (`/tmp/media` on Lambda).

A static page built from the snapshot therefore cannot serve its images from S3 + CloudFront
without extra wiring: either its media URLs point back to the editor Function URL (putting
Lambda and CMS code back on the public path, with per-view Lambda cost and ephemeral-cache
derivative work), or the URLs do not resolve on the static host at all.

Media privacy still matters. Media library uploads are published records, but private uploads
from public forms (ADR 0045, planned/unbuilt) and unpublished or trashed records must never be
copied to a public bucket.

## Options considered

### Option A: Publish referenced media objects into the public snapshot bucket and expose URLs in snapshot objects

Copy public-safe media objects (originals and preset variants needed by the model/site, under
versioned keys such as `media/{id}/{version}/{preset}.{ext}`) to the existing public snapshot
bucket, served by the existing CloudFront distribution with origin access control. Each
snapshot record JSON carries an explicit public asset map (or resolved public URLs) for media
fields and rich-text image nodes so consumers never guess editor URLs.

- Benefits:
  - One public bucket and one CloudFront distribution; no Lambda on any public asset path.
  - Versioned keys avoid stale CloudFront caches when an image or crop is replaced and reduce
    the need for invalidations.
  - Snapshot output is self-describing for static builders (IDs in `data` can stay untouched
    if asset metadata lives in a companion `assets` map).
- Costs and risks:
  - Snapshot publication needs access to media metadata/presets and the media store, crossing
    today's narrow `content.Publisher` interface (port or composition change in `cmd/umlaut`).
  - Cleanup must reference-count assets so unpublishing one record never deletes a file still
    used by another published record or locale.

### Option B: Replicate published media library originals to a second public media bucket via S3 replication

Use S3 bucket replication from `MediaBucket` to a dedicated public media bucket behind a
CloudFront origin, without involving the content publisher.

- Benefits:
  - Decoupled from content publish transactions and code changes in `content`.
- Costs and risks:
  - Bucket-level replication cannot filter by record publish state, field usage or ADR 0045
    private uploads — it replicates every object in the source prefix. Filtering by key prefix
    would force media storage layout to encode visibility rules.
  - Derivatives generated on the editor plane still would not exist in the bucket unless
    generated ahead of time and uploaded to S3.
  - Second bucket and replication policy to operate and secure.

### Option C: Keep serving `/media/` from the Go server on Lambda

- Benefits:
  - Zero code change.
- Costs and risks:
  - Contradicts ADR 0051's core security and cost promise; every public image request runs CMS
    code and regenerates uncached derivatives on cold `/tmp`.

## Decision

Proposed: **Option A**, with these constraints:

1. Only media library records (published media entities, never form-private or unpublished
   records) and only variants from configured presets (plus the original when a consumer
   needs it) are written to the public bucket, under `media/` with a content version component
   in the key.
2. The snapshot object format gains a documented media/asset representation (contract first,
   before code): `data` keeps field values, and the snapshot record adds resolved public URLs
   and image facts (width, height, alt text, focal point/crop outcome) for referenced media so
   static consumers do not need a media database lookup. Rich-text image nodes carry or resolve
   to the same asset entry.
3. The public site only needs media referenced by published records. Admin previews and draft
   previews keep using authenticated server routes from private originals, so unpublished
   crops or replacement files never become public before publication.
4. Cleanup of superseded media versions is conservative (delete only keys not referenced by
   any current published snapshot object, or run as part of reconciliation) and must not run
   as a blind bucket sweep of private source prefixes.

## Consequences

- Requires changing how snapshot records expose media (snapshot JSON contract, documented in
  `documentation/reference/` and tested in `internal/snapshot`), not a REST API route change
  unless the REST media representation changes too.
- `internal/snapshot` and `cmd/umlaut/serve.go` gain a media-aware composition step; domain
  packages keep importing no AWS SDK packages (`content` defines a narrow port if needed).
- Image delivery moves from `gorklet`-on-Lambda per public request to build-at-publish (or
  publish-time preset materialisation). Upload/publish work increases slightly, visitor work
  drops to zero compute.
- Follow-up implementation task: `umlaut-ic8.2` (blocked by ADR acceptance task `umlaut-6ow`).


## Implementation scope note (recorded 2026-12-29)

Accepted by the human owner on 2026-12-28 (`umlaut-6ow` closed). Implementation bead `umlaut-ic8.2`,
branch `feat/snapshot-public-media` (stacked on `feat/scheduled-publication`). Fixed decisions before code:

- **Snapshot format (contract-first):** `contracts/snapshot/record.schema.json` gains an optional `assets`
  object map `mediaID -> mediaAsset` (defined in `$defs/mediaAsset` and `$defs/assetVariant`), with golden
  example `contracts/snapshot/media-record.example.json` validated and asserted against real publisher
  output. `data` keeps media ID values unchanged (`snapshot_version` stays `1`: `assets` is an optional,
  additive field per the format's additive evolution rules, documented in `documentation/reference/snapshot.md`).
  `mediaAsset` has required `url`, `width`, `height` (integers >= 0, 0 when unknown such as SVG metadata),
  `alt` (media `alt` field, falling back to media `title` when empty), `mime` (original MIME type) and
  `variants` (non-empty map of `url`, `width`, `height`), plus optional `focal` `{x, y}` (copied unchanged
  from `data.focal_x`/`data.focal_y` when both are present). `url` is the default display URL: `large`
  preset variant when present, otherwise the first preset alphabetically, otherwise `original`.
- **Versioned public keys and URLs:**
  - Files are written to the public snapshot sink under `media/<id>/<version>/original.<ext>` and, for
    raster records (`originalExt` mime match, non-empty `deriver`), one `<preset>.webp` per configured
    preset, rendered through `deriver.Variant` with `Format: "webp"` and the **published** record's
    `focalOf`/`cropOf` (`rec.Data` of `Get(..., publicOnly: true)`, i.e. `Live`). Variant dimensions come
    from `image.DecodeConfig` of the produced bytes (not just preset target dims, because `scale-down`
    never enlarges). `variants` always contains `"original"`; for SVG/PDF or no deriver it contains only
    `"original"`.
  - `<version>` is `strconv.FormatInt(rec.LastPublishedAt.UnixNano(), 10)` when `LastPublishedAt` is set,
    otherwise the first 12 hex chars of SHA-256 of the original bytes.
  - Public URL for object key `k`: when base URL (`--snapshot-public-url` / `UMLAUT_SNAPSHOT_PUBLIC_URL`)
    is configured, `strings.TrimRight(baseURL, "/") + "/" + k` (absolute CloudFront URL on AWS); when base
    URL is empty, `"/" + k` (root-relative `/media/...`, useful when a single host serves the snapshot).
    `lambda.yaml` gains parameter `SnapshotPublicUrl` (default `""`) and passes `UMLAUT_SNAPSHOT_PUBLIC_URL`
    to `Function` and `WorkerFunction` (`SnapshotPublicUrl` stack parameter documented to take the
    public-snapshot stack's `DistributionDomainName` as `https://<domain>`).
- **Port and provider composition (no AWS SDK in content/snapshot domain):**
  - `internal/snapshot` defines `MediaProvider` interface (`ResolvePublicMedia(ctx, mediaID) (*ResolvedMedia, error)`
    returning `(*ResolvedMedia)(nil), nil` when the media ID has no published media-library record or an
    unsupported MIME type, and an error on transient storage/derivation failure) and `MediaAsset` /
    `ResolvedMedia` (`Asset MediaAsset`, `Files map[string][]byte` keyed by full sink object keys) types,
    plus option `WithMediaProvider(MediaProvider)`. `internal/media` does not import `snapshot`'s Sink —
    `media` implements the `snapshot.MediaProvider` interface via `NewPublicAssetProvider(s *media.Service, baseURL string)`
    using `media.Service`'s existing `content`, `store` and `deriver` (`*derive.Deriver` gains
    `PresetNames() []string` returning sorted preset names, or reads from service-held preset names passed
    to `WithDeriver` — concrete: `derive.Deriver.PresetNames() []string` added in `derive`).
  - Resolution calls `s.content.Get(ctx, "media", id, true)` (`publicOnly: true` — enforces `Published` and
    non-trashed, returning `Live` as `Data`). Unpublished, trashed, deleted or nonexistent media resolve to
    `nil, nil`: no `assets` entry is emitted and no files are copied publicly. Private form uploads (if ever
    added under ADR 0045) are not published media-library records and are never resolved.
  - Referenced media IDs are collected from the published `data` object by schema field traversal:
    `f.IsMediaRef()` fields (both single string and `Multiple` `[]any` ID lists), `richtext.MediaIDs` on
    rich-text fields, recursing into `Group` (single map and `Repeatable` list) and `Blocks` entries; for
    collection `schema.MediaType` itself the record's own ID is included so every media JSON record also
    carries `assets[ownID]` with its own public file URL. For locale objects `resolved.Data` from
    `ResolveLocale` is used, so each locale JSON carries only the assets its `data` references.
- **Writing and cleanup:**
  - `recordBody` is extended to also return `assetFiles map[string][]byte` and render `html` via
    `richtext.WithMediaURL` when `p.media != nil`: URLs come from the current object's `assets[id].url`
    for resolved published assets; for an unresolved (unpublished) media ID the resolver returns `""`
    (empty `src=""`, never an editor `/media/...` URL that would expose editor server paths to visitors).
    When `p.media == nil`, rendering is byte-identical to before (existing goldens unchanged).
  - In `ApplyDelta` variant/original files are written via `putVersionedRetry` alongside the record JSON/MD
    before `index.json`/`manifest.json` updates, so a failure to write media files fails the delta and
    keeps the durable `public_sync_jobs` dirty marker for retry. Media files are **not** deleted on
    per-record deltas (another published record or locale may reference them).
  - Cleanup runs only during full `Publisher.Sync` for the built-in `media` collection (full reconcile,
    `SyncPublic` and startup sync): resolved published media keys are added to `keep` for the type's
    prefix, and the existing sweep deletes only keys under `media/` in the **public sink** that are not in
    `keep` (superseded versions of published media and files of since-unpublished media). The private
    originals bucket/store is never listed or swept.
- **Composition and deployment:** `cmd/umlaut/serve.go` sets `snapshot.WithMediaProvider(...)` on the
  publisher it builds when `sink != nil`. `cmd/umlaut-worker` scheduled-publish builder also sets the
  same media provider (using private S3 originals `UMLAUT_MEDIA_S3_BUCKET` and `Deriver` from presets)
  so scheduled publishes carry public asset URLs too. `deploy/lambda.yaml` gains parameter
  `SnapshotPublicUrl` and env `UMLAUT_SNAPSHOT_PUBLIC_URL` on both functions. Preview routes, REST media
  endpoints and admin thumbnails stay unchanged (draft/admin previews continue using authenticated
  server routes per constraint 3). Docs updated in `documentation/reference/snapshot.md` and
  `site/content/developer-guide/building-a-site.md`.
