# 0028 Non-destructive crop box

- Status: Accepted
- Date: 2026-12-22

## Context

Editors need to choose the part of an image a preset shows, not only the point it is anchored on
(focal point, ADR 0027). The product's parity list requires a crop box that leaves the original
untouched. The reference product keeps crops out of its first version and treats them as a later
extension of the image field; Umlaut takes the crop now, and records that difference here.

## Options considered

1. Crop the original on upload or on save. Simple to serve, but destroys information the editor may
   want back and makes every crop change a new original.
2. Store the crop with the record and apply it when a derivative is built. The original stays as
   uploaded; a crop change needs no re-upload.
3. Ask gorklet for a crop query parameter. Gorklet's query has no crop, and adding one there would
   make the Umlaut feature depend on a library change.

## Decision

Option 2. A media record holds four numbers, `crop_x`, `crop_y`, `crop_w` and `crop_h`: the origin and
size of the crop as fractions of the image, each within `[0, 1]`. They are all set or none is set;
an origin lies in `[0, 1)`, a size in `(0, 1]`, and the rectangle stays inside the image. Content
validation refuses anything else, so the stored record is always usable.

When a derivative is built, the deriver cuts the original to the crop, rounding outward to whole
pixels, and passes the result to gorklet as PNG. The crop is part of the cache key, so a cropped and an
uncropped variant never share a file. The original is never written.

Focal points are validated the same way: each axis lies within `[0, 1]`.

## Consequences

- A crop change makes new variants; old ones stay cached under their own keys until purged with the
  record.
- A cropped variant decodes and re-encodes the original once per variant, inside a transform slot.
  Only cropped presets pay this.
- The intermediate crop is PNG, so it is lossless before the preset is encoded.
- The reference product's later crop design may differ; a migration would map its stored values onto
  these four fields.
