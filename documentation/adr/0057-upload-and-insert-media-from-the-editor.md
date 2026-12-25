# 0057 Upload and insert media from the editor

- Status: Accepted
- Date: 2026-12-25

## Context

ADR 0053 asks for upload and picker inside the editor. Image and file fields only pick existing
records, and rich text has no control for its image node (ADR 0031). An upload creates a draft media
record, and public output omits images that are not published.

## Options considered

1. **Send files with the record form.** Mixes two lifecycles and cannot serve rich text.
2. **One drawer to pick or upload, for fields and rich text**, over an authenticated upload that
   answers JSON.
3. **Publish on upload.** Simple, but an abandoned draft article would leave public files behind.

## Decision

Option 2. The drawer reuses the existing media service and checks, so types and limits stay the same.
An upload stays a draft. The editor marks draft media, and publishing a record that uses draft media
offers to publish those files too, when the user may publish media. Without JavaScript the current
picker remains.

## Consequences

- One component covers fields and rich text.
- Publishing can touch more than one record, so the confirmation names each file.
