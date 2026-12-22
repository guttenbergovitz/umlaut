# 0026 Image delivery with gorklet

- Status: Accepted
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

Accepted: Option A. Deployment stays one process and one binary, which is the priority: simple
to deploy and batteries included. Option B is rejected for now because it adds a second service, a
shared volume and a second configuration to keep in step.

1. Umlaut owns assets: uploads, validation, original storage, alt text, title and focal point, and the
   record checks for each request. Originals are served directly when no derivative is requested.
2. Umlaut imports `github.com/guttenbergovitz/gorklet/pkg/gorklet` and calls `Transform` in process.
   Presets are umlaut's own table. Each derivative is built from explicit parameters.
3. Umlaut builds what the library does not: a disk cache of variants under the media folder, one
   generation per variant at a time (single flight), a bound on concurrent transforms that answers
   `503` with `Retry-After` when full, and purge of a variant when its original is replaced or deleted.
4. A derivative request `/media/{id}/{preset}.{ext}` is answered only for a published raster record.
   Original files are never touched by a transform.

## Consequences

- One process, one binary, one storage folder. No extra service to run.
- Umlaut owns the cache and the concurrency bound. These are new code paths with their own tests,
  and they must not allow an unbounded decode (the library's limits apply to every call).
- Derivative items of the media inventory wait for this decision: derivatives from presets, derivative
  generation under concurrent requests and the low-quality placeholder preset.
- Items that do not depend on delivery can go ahead: the media library with uploads, originals,
  metadata, the non-destructive crop box, file and image fields, and the inline picker.
