# 0027 Media derivative URLs and presets

- Status: Accepted
- Date: 2026-12-22

## Context

Published raster originals need named derivatives at stable URLs (`/media/{id}/{preset}.{ext}`), so
pages and themes can refer to a size without knowing its pixels. The reference product serves them
through its media server, with presets read from a configuration file and a purge when a record is
deleted (its ADR 0052). Umlaut embeds gorklet's transform library (ADR 0026), so the same decisions
apply here, with the configuration format and the environment names adapted to Umlaut.

## Options considered

1. Presets in the content model (`schema` YAML). Keeps one configuration file, but a preset change
   would then be a model change, with its migration and review, for a setting that is deployment
   configuration.
2. Presets in a separate file named by an environment variable, validated at startup. Changes take
   effect on restart and do not touch the content model.
3. Presets hard-coded. Simplest, but every size change would be a code change.

## Decision

Option 2. Presets come from the YAML file named by `UMLAUT_MEDIA_PRESETS`, a `presets` map of name to
`width`, `height` and `fit` (`cover`, `contain`, `fill` or `scale-down`). Unknown keys and invalid
presets stop the server at startup. Without the variable the three reference presets apply:

- `thumb`: 320 × 320, `cover`
- `card`: 800 × 600, `cover`
- `large`: 1600 wide, `scale-down` (never enlarged)

The YAML format replaces the reference's TOML so that Umlaut needs no second configuration parser; the
keys match the reference's preset table.

Derivatives are served at `/media/{id}/{preset}.{ext}` while the record is published. `ext` is `webp`,
`jpg`, `jpeg` or `png`. AVIF is not served by this route yet: the output needs gorklet's AVIF encoder
to be tested in the image build, and that decision is open. Only raster originals (JPEG, PNG, GIF,
WebP) have variants. Unknown presets, formats, non-raster media and unpublished records answer `404`.
A busy deriver answers `503` with `Retry-After: 1`. Variants carry a strong `ETag`, a `304` for a
matching `If-None-Match`, and `Cache-Control: public, max-age=3600`, like originals. The focal point is
passed to the transform as a gravity anchor. Deleting a media record through the admin panel purges its
cached variants; a failed purge is logged, because the record is already gone and so is its URL.

The admin panel's own derivative route (`/admin/media/{id}/{preset}.{ext}`, for editors, `private,
no-store`) is not part of this ADR and follows with the panel's preview work.

## Consequences

- A focal point change produces a new cache key, so it needs no purge.
- The `Version` of a derivative is the original's file name. Originals are never replaced, so a
  variant never goes stale; if replacement is ever added, the version must change with it.
- Several processes on one media path may each render a variant once. Single flight covers one
  process only (ADR 0026).
- Variant URLs are not versioned, so public caching stays at one hour.
- AVIF output and the admin preview route are follow-up work.
