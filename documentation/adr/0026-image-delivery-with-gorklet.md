# 0026 Image delivery with gorklet

- Status: Proposed
- Date: 2026-12-22

## Context

Umlaut stores media originals and must serve derivatives for named presets at stable URLs
(`/media/{id}/{preset}.{ext}`), with focal-point crops, bounded work under load and cached responses.
Gorklet is the Go image proxy that matches murklet's request contract. Its library, `pkg/gorklet`,
exposes one function, `Transform(src, query, limits)`. Its ADR 0008 states that origin fetching,
cache, watermarks, metrics and the server handler are not in the package. They stay in the server and
need their own decision. Presets are server configuration (`[presets.<name>]`) and are not part of the
library call, so umlaut passes explicit parameters (`w`, `h`, `f`, `gravity=fp:<x>:<y>`) built from its
own preset table.

The reference product embeds murklet as a library (its ADR 0048). Gorklet's library has no cache, so the
same embedding would require umlaut to rebuild single-flight generation, a worker bound and cache
purging that gorklet's server already has.

## Options considered

### Option A: Embed `pkg/gorklet` as a library

- Benefits: one process. Umlaut owns preset names, origins and URLs.
- Costs and risks: umlaut must build the cache, request coalescing, the concurrency gate, `503` under
  load and cache purge on replacement or deletion. Each is a known source of bugs (ADR 0015 in the
  reference product), and gorklet already has them tested.

### Option B: Run gorklet as a server beside umlaut, over umlaut's media folder

- Benefits: caching, coalescing, limits, metrics, validators and the `503` contract come from gorklet
  unchanged. Umlaut keeps the stable URLs and the record checks, and proxies gorklet's response.
- Costs and risks: a second process and a shared volume for the media folder. Preset names must match
  between umlaut and gorklet's configuration. Umlaut sends explicit parameters, so the names matter only
  for the cache key, not for the transform.

## Decision

Proposed: Option B.

1. Umlaut owns assets: uploads, validation, original storage, alt text, title and focal point, and the
   record checks for each request. Originals are served directly when no derivative is requested.
2. A derivative request `/media/{id}/{preset}.{ext}` is answered only for a published raster record.
   Umlaut resolves the record, builds the parameters from its preset table and proxies the request to
   gorklet's `/load` with a signed URL. Gorklet's `ETag`, `304` and `503` with `Retry-After` pass
   through unchanged.
3. Gorklet reads originals only from the media folder, through a local origin with `presets_only` off.
   Umlaut signs each request, so the proxy is not an open resize service.
4. Replacing or deleting an original calls gorklet's cache purge with the variants' keys.

Option A is kept for a single-binary deployment. It needs its own ADR before any cache is written.

## Consequences

- Deployments run two processes and share the media folder. Docker Compose already fits this.
- The preset table lives in umlaut. Gorklet's configuration needs no presets for umlaut's requests.
- Derivative items of the media inventory wait for this decision: derivatives from presets, derivative
  generation under concurrent requests and the low-quality placeholder preset.
- Items that do not depend on delivery can go ahead: the media library with uploads, originals,
  metadata, the non-destructive crop box, file and image fields, and the inline picker.
