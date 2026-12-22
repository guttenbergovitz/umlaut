# 0031 Images, tables and embeds in rich text

- Status: Accepted
- Date: 2026-12-22

## Context

ADR 0030 defines the rich text tree with text only. Editors also need images from the media library,
tables, and video or social embeds. Embeds bring a risk: third-party HTML and requests to providers the
editor chose.

## Options considered

1. Images as URLs. Breaks when a file moves, and bypasses the media rules (ADR 0029).
2. Tables and embeds as raw HTML. Unsafe and impossible to validate.
3. Typed nodes that reference the library, a fixed table grammar, and an allowlist of embed providers
   with stored, validated metadata.

## Decision

Option 3.

**Images.** An `image` block node holds `media` (a media record ID, never a URL), an optional `alt`
(at most 1000 characters) and an optional `caption` (at most 500). Writes require an existing media item
with an image original. A media item cannot be deleted while a document uses it. The renderer omits an
image whose media is not published in the requested mode, so public pages never show unpublished files.

**Tables.** A `table` block node has an optional caption and 1 to 100 rows; a row has 1 to 20 cells.
Cells are `tableCell` or `tableHeader` with `colspan` and `rowspan`, both 1 by default. Every row covers
the same number of columns and cells do not overlap. Spans above 1 are refused until merging is enabled.
Header cells get `scope` attributes. Tables do not nest. Column widths are not stored; the theme decides
presentation.

A `table` field stores one table. Its options are the allowed cell kinds (`text`, `link`, `image`), the
header placement (`none`, `row`, `column`, `both`), maximum rows and columns, and whether a caption is
shown.

**Embeds.** Video and social embeds use oEmbed only, and only from a fixed allowlist:

- video: YouTube, Vimeo and Dailymotion;
- posts: Bluesky and X;
- maps: place, search and coordinate links are parsed, with no request made.

The server asks a provider's fixed endpoint with a canonical link built from the parsed ID. It never asks
an address an editor typed. Requests have a 5-second timeout, a 64 KB response limit and no redirects.
The result is stored with the value, so reads, previews and publication do not contact the provider.
Provider HTML is never stored or rendered. Players load on click: the page shows a link with a thumbnail
and works without scripts, and a small script swaps in a player from the provider's fixed template.

## Consequences

- A media item used in a document is protected from deletion, so a page cannot break silently.
- Embeds and tables add validators and tests, each before its editor control.
- A failed provider request keeps the link and reports the error; the stored value stays valid.
- Responsive image sizes come from the derivative presets (ADR 0027) without changing stored documents.
