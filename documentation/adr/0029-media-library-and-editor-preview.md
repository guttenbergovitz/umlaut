# 0029 Media library and editor preview

- Status: Accepted
- Date: 2026-12-22

## Context

Editors manage media in the admin panel: they browse a library, upload files, choose a focal point and
a crop, and check the result before publishing. The reference product provides these views with its
media server (its ADR 0012 and 0052). Umlaut has the server pieces (ADR 0026, 0027, 0028); this ADR
decides how the panel reaches them.

## Options considered

1. Render previews from the public routes. Simple, but drafts have no public URL, so an editor could
   not see what they are about to publish.
2. A separate editor route for files, with its own access check and a private cache policy. Drafts are
   visible to readers of the record, and nothing is cached in a shared cache.
3. Serve the previews from a different host or a signed URL. More moving parts for no gain at this scale.

## Decision

Option 2. Editors reach a record's files at `GET /admin/media/{id}/{file}`. The file is the original
(`original`, without an extension, or `original.{ext}`) or a preset (`{preset}.{ext}`, ADR 0027). The
request needs a session and the read right on `media`; the record must be visible to the viewer under
their scope. A refusal is a status code, not a page: 403 without the right, 404 for a record the viewer
may not see. The answer carries `Cache-Control: private, no-store`. Drafts are served here and nowhere
public.

The route is dispatched by the panel's type dispatcher, not by the mux: a `/admin/media/{id}/{file}`
pattern conflicts with the existing `/admin/{type}/drawer/new` pattern, which the vendored script uses.

The media library is a grid of cards by default, with a table on `?view=table`. Each card shows the
thumbnail (the `thumb` preset when the deployment defines one and the file is not an SVG, otherwise the
original), the title, the type and size, and the publication status. The picker's options carry the same
thumbnail, so the drawer shows previews too. Files that are not images have no thumbnail.

A saved media record's editor shows the preview: the image with its focal marker and crop rectangle, the
mode buttons (focal point, crop box, reset crop), and the file's facts, with the public URL when the item
is published. The admin script drives the controls from the form's fields. The file fields (`filename`,
`mime`, `bytes`, `width`, `height`) are read-only in the editor; the upload sets them.

## Consequences

- Drafts are visible to editors through the panel, and the public route still shows published records
  only.
- A preview of a preset makes a variant on first view, like a public request does. Variants are cached
  on disk and purged with the record (ADR 0027).
- The record's read right decides who sees a file. Someone who may read the record but not the media
  type's files cannot see them; that is the same rule the panel applies to the record itself.
- The browser tests in `e2e/tests/media.spec.js` cover the controls the script drives: a click sets the
  focal point, a drag sets the crop, and both survive a save and a reload.
- Not yet: the drawer's upload, the document list of downloadable files, and private storage for public
  form uploads remain open in the parity list.
