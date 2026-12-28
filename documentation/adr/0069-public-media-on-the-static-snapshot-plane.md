# ADR 0069: Public media on the static snapshot plane

- **Status:** Proposed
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
