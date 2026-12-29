---
title: "Build a site with umlaut"
description: "How an external static site generator (Astro, Hugo, Eleventy or custom) reads published content, blocks, rich text and media, and previews drafts."
weight: 15
---

umlaut is headless: it owns the content model, the editorial panel, permissions, media library, approval workflow and published delivery. **Your static site generator project owns page HTML, components, CSS, URL structure, builds and hosting.** umlaut never renders your page templates or runs your SSG build.

This page gives you the exact formats and shapes to wire an external generator into umlaut.

## 1. Two ways to read published content during a build

A static build can read published content in two ways. In **both** cases, visitors afterwards receive only static files from your CDN — reading the umlaut REST API *during a CI build* does not put umlaut on the public request path, as long as your site is not server-rendered on demand against the API.

| | Read the snapshot files (directory or S3) | Read the REST API at build time |
| --- | --- | --- |
| What you fetch | `manifest.json`, `<type>/index.json`, `<type>/<id>.json` from a folder or S3 bucket | `GET /api/v1/{type}?pattern=…` and `GET /api/v1/{type}/{id}` |
| Credentials at build time | Local filesystem access, or IAM role to read S3 | None for public published reads (unless you need fields hidden by role rules) |
| Ordering of lists | `index.json` lists IDs ascending by ID; sort by a date/slug field inside `data` in your build if you need another order | Use a declared `access_pattern` (for example `sort: publish_on`) — the database/index returns items in that order, cursor-paged |
| Build availability requirement | Only the snapshot files/bucket must be reachable | The umlaut server/API must be reachable from the build runner |
| Works today end to end | Yes for text, blocks, relations and translations; **media files themselves are served by umlaut today** (see section 4) | Yes for reading JSON over HTTP; media files are served by umlaut too |
| Best for | Pure static estates where the builder syncs a published snapshot from S3 and then runs offline | Builds that already use REST, want server-side `access_pattern` ordering or partial page updates during build |

Local and CI pattern for snapshots: run `umlaut serve --snapshot-s3 <bucket>` on AWS (or `--snapshot-dir <dir>` elsewhere), and in your site repository's build step download the snapshot prefix from S3 (e.g. `aws s3 sync s3://…/.snapshot-cache` with build-role credentials) before running `astro build` or `hugo`. Your build never needs an umlaut admin token to read S3 snapshot objects.

## 2. Snapshot file format (today)

When `--snapshot-dir DIR` or `--snapshot-s3 BUCKET` is set, publishing, unpublishing, trashing or deleting a record updates only the objects affected by that change (incremental delta outside the content write lock, ADR 0070):

```
manifest.json
llms.txt
articles/
  index.json
  <id>.json
  <id>.md
  pl/                       # only for locales with a resolved version (localisation mode other than shared)
    <id>.json
    <id>.md
media/
  index.json
  <id>.json                 # published media library records carry their metadata in data
```

Exact shapes:

- **`manifest.json`**
  ```json
  {"snapshot_version":1,"generated_at":"2026-12-28T10:17:58Z","types":["articles","authors","media","settings"]}
  ```
  `snapshot_version` is the format version (`1`; see ADR 0075). `generated_at` is the time of the last type sync. `types` is the sorted list of every collection type written, including built-in `media`. Full schema reference: [Snapshot format](../../reference/snapshot/).
- **`<type>/index.json`**
  ```json
  {"type":"articles","count":1,"ids":["bb965d4148a4b83331098377ca865eb5"]}
  ```
  `ids` is the list of currently published (non-trashed) record IDs sorted **ascending by ID** — not by date or menu order. Non-default locales do **not** have their own `index.json`; base IDs come from `<type>/index.json`, and you look for `<type>/<locale>/<id>.json` per locale.
- **`<type>/<id>.json`** — one published record with `data` holding the published `live` field values:
- **`<type>/<id>.md` and `llms.txt`:** `.md` is a simple Markdown text rendition (YAML front matter with `id`, `type`, publication timestamps, then `# <title>` and `**field:** value` lines — nested objects print as Go-style values, so it is meant for text/LLM consumption, not page layout). `llms.txt` is a short index linking each `<type>/index.json`.
- **Object metadata on S3:** snapshot objects are written with `Cache-Control: public, max-age=60` and `application/json` / `text/markdown; charset=utf-8` content types. Visitors and CloudFront may see a previous version for up to 60 seconds after publish/unpublish (no cache invalidation call is made).
- **Incremental sync and pending state (ADR 0070):** a publish commits in the database first and then writes only the affected record's files outside the write lock, guarded by object versions and ETag conditional writes. If S3 is briefly unavailable after the database commit, the REST response still returns `200` with `"published": true` and `"public_copy_pending": true` (and unpublish returns `"published": false, "public_copy_pending": true`); umlaut keeps a durable retry marker and delivers the public copy on a later publish or reconcile. Unpublish/delete public removal can therefore trail by one retry rather than failing the database commit. A full reconcile runs at server start-up (unless `--skip-startup-sync`) and via `SyncPublic`.

### Full example: snapshot record and its model
<!-- example: snapshot-record -->
```json
{
  "id": "01a1b2c3d4e5f60718293a4b5c6d7e8f",
  "type": "pages",
  "data": {
    "title": "Autumn campaign",
    "slug": "autumn-campaign",
    "author": "9f8e7d6c5b4a39281706f5e4d3c2b1a0",
    "cover": "11223344556677889900aabbccddeeff",
    "body": {
      "type": "doc",
      "content": [
        { "type": "heading", "attrs": { "level": 2 }, "content": [{ "type": "text", "text": "Why static delivery" }] },
        { "type": "paragraph", "content": [
          { "type": "text", "text": "Fast and " },
          { "type": "text", "text": "reviewed", "marks": [{ "type": "bold" }] },
          { "type": "text", "text": " with a " },
          { "type": "text", "text": "link", "marks": [{ "type": "link", "attrs": { "href": "https://example.org/more" } }] }
        ] },
        { "type": "bulletList", "content": [
          { "type": "listItem", "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "No database on the public path" }] }] },
          { "type": "listItem", "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "Predictable build input" }] }] }
        ] },
        { "type": "image", "attrs": { "media": "11223344556677889900aabbccddeeff", "alt": "Layered paper sheets", "caption": "One boundary, two planes" } },
        { "type": "table", "attrs": { "caption": "Delivery planes" }, "content": [
          { "type": "tableRow", "content": [
            { "type": "tableHeader", "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "Plane" }] }] },
            { "type": "tableHeader", "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "Hosting" }] }] }
          ] },
          { "type": "tableRow", "content": [
            { "type": "tableCell", "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "Public site" }] }] },
            { "type": "tableCell", "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "CDN / S3" }] }] }
          ] }
        ] },
        { "type": "embed", "attrs": { "provider": "youtube", "id": "dQw4w9WgXcQ", "title": "Studio walkthrough", "thumbnail": "https://i.ytimg.com/vi/dQw4w9WgXcQ/hqdefault.jpg" } }
      ]
    },
    "teaser": { "heading": "Ready for autumn", "link_label": "Explore" },
    "sections": [
      { "type": "hero", "heading": "Campaign hero", "lead": "A short intro", "action_note": { "type": "doc", "content": [{ "type": "paragraph", "content": [{ "type": "text", "text": "Details below" }] }] } },
      { "type": "quote", "quote": "Clean and calm.", "author": "9f8e7d6c5b4a39281706f5e4d3c2b1a0" }
    ]
  }
}
```

The example above uses a `pages` model like this:

<!-- example: model -->
```yaml
locales:
  default: en
  supported: [en, pl]
collections:
  authors:
    name: Authors
    fields:
      name: {type: text, required: true}
  pages:
    name: Pages
    icon: edit
    workflow: approval
    label: title
    localisation: {mode: fields, public_fallback: none}
    fields:
      title: {type: text, required: true, max_length: 120, localized: true}
      slug: {type: slug, from: title, required: true}
      author: {type: relation, to: authors}
      cover: {type: image}
      body: {type: richtext, localized: true}
      teaser:
        type: group
        fields:
          heading: {type: text}
          link_label: {type: text}
      sections:
        type: blocks
        repeatable: true
        blocks:
          hero:
            label: Hero
            fields:
              heading: {type: text, required: true}
              lead: {type: textarea}
              action_note: {type: richtext}
          quote:
            label: Quote
            fields:
              quote: {type: textarea, required: true}
              author: {type: relation, to: authors}
```


### Rich-text `html` map and `snapshot_version` (built, ADR 0075)

Snapshot objects produced with a model (as `serve` always configures) include `html` alongside `data` whenever the record has non-null rich-text values:

- `html` maps a rich-text field path (`"body"` top-level, `"teaser.note"` inside a single group, `"sections.0.body"` at 0-based block index `i`) to safe HTML rendered by `richtext.RenderHTML`, leaving `data` untouched. Example fragment:
  ```json
  {
    "id": "r1",
    "type": "pages",
    "data": { "body": { "type": "doc", "content": [ { "type": "paragraph", "content": [ { "type": "text", "text": "Hello" } ] } ] } },
    "html": { "body": "<p>Hello</p>" }
  }
  ```
- With `html`, an Astro site can render rich text directly without the JSON walker below: `<div class="prose" set:html={record.html.body} />`. `RenderHTML` currently emits image URLs `/media/<mediaId>/large.webp` and link-style embed cards (`<figure class="rich-embed">`), so style semantic tags in your CSS and allow provider hosts in your CSP if you add click-to-play players.
- Machine-checked JSON Schemas and golden examples for the snapshot format are in `contracts/snapshot/` (enforced by Go tests) and summarised in [Snapshot format](../../reference/snapshot/).

Built delivery features: incremental per-record snapshot sync outside the write lock (ADR 0070), the `snapshot_version` and `html` rich-text map (ADR 0075), and public media files with `assets` URLs (ADR 0069 — see Section 4).

## 3. Field values in `data` (REST and snapshot share the same shapes)

Field values in `data` are the same whether you read a snapshot record or `GET /api/v1/{type}/{id}`:

| Field type in YAML | JSON value in `data` | Notes |
| --- | --- | --- |
| `text`, `textarea`, `email`, `url`, `slug`, `date` | string (or omitted) | `date` is `YYYY-MM-DD` |
| `datetime` | string | RFC 3339 in UTC |
| `number`, `integer` | number | `min` / `max` validated on write |
| `boolean` | `true` / `false` | |
| `select` (`multiple: false`) | string (one option value) | Option labels live in YAML and are shown in the panel; API returns the **value** |
| `select` (`multiple: true`) | array of strings | Distinct values from `options` |
| `relation` (`multiple: false`) | record ID string | IDs of target records; **not expanded** into nested objects in REST or snapshot |
| `relation` (`multiple: true`) | array of record ID strings | Order is kept as edited |
| `image` / `file` | media record ID string | `multiple: true` makes it an array of media record IDs (check `multiple` — not `repeatable` — on reference fields) |
| `video` | object `{provider, id, hash?, title, thumbnail}` | `provider` is `youtube` or `vimeo` |
| `menu` | array of items: `label`, then `record` `{type, id}` or `url` or neither, then `children` | A tree. `label` is a string or an object by language; an item with a `record` may have none. See below |
| `table` | a rich-text document containing one `table` node | Header placement and caption follow the field's `header` / `caption` options |
| `group` (without `repeatable`) | object of its `fields` | Empty optional group is omitted or `{}` |
| `group` (with `repeatable: true`) | array of field objects | Ordered as written in the panel |
| `blocks` (`repeatable: true`) | array of block entry objects | **Each entry has `"type": "<blockName>"` plus that block's fields directly on the same object — there is no nested `fields` key.** See `sections` in the example above. |
| `seo: true` on a collection | adds `seo_title`, `seo_description`, `seo_canonical`, `seo_noindex` fields | Standard search metadata preset |
| `repeatable: true` on scalar fields | array of that scalar type | Capped by `max_items` |

### Rendering blocks and relations in Astro

Because block entries are data objects with `"type"`, an Astro site maps block names to its own components — umlaut stays out of your page layout:

```astro
---
// src/components/PageSections.astro — inside your Astro project
import Hero from "./blocks/Hero.astro";
import Quote from "./blocks/Quote.astro";

const components = { hero: Hero, quote: Quote };
const { sections = [] } = Astro.props;
---
{sections.map((entry) => {
  const Block = components[entry.type];
  return Block ? <Block {...entry} /> : null;
})}
```

`entry` spreads `type` along with `heading`, `lead`, etc., into your component, so each component reads its own fields (e.g. `Astro.props.heading`). For rich-text fields inside a block (`action_note` above), render with the helper below or the pre-rendered `html` map (ADR 0075).

**Resolving relations and slugs during a build:** relations store record IDs, so build a lookup map (`Map<id, record>`) in your build for the target type before rendering pages (with snapshots: read `<type>/index.json` and the listed `<id>.json` files in parallel; with REST: page through `GET /api/v1/{target}?pattern=all` — or a declared access pattern — until `has_next` is false). URL slugs live in `data.slug` (or the name of your slug field); umlaut does not dictate your public URL structure. Slugs are unique in the default language and are not translated; non-default locale URLs should use locale-prefixed routes rather than localised slugs today.

### Rendering content shared by many pages

A block may hold a record that other pages use too, such as a call to action ([how to model it](../content-model/#content-used-on-many-pages)). This function puts the record in place of its ID. `shared` names the block, its field and the type; `find(type, id)` returns the published record, or nothing when there is no such file.

<!-- example: shared-js -->
```js
export function withShared(sections = [], shared, find) {
  return sections.flatMap((entry) => {
    const filled = { ...entry };
    for (const [field, type] of Object.entries(shared[entry.type] ?? {})) {
      filled[field] = find(type, entry[field]);
      // The record is not public, so the page shows nothing in its place.
      if (!filled[field]) return [];
    }
    return [filled];
  });
}
```

```js
withShared(page.data.sections, { shared_cta: { item: "ctas" } }, find);
```

The component of `shared_cta` then reads `Astro.props.item.data.title`. In a snapshot, `find` reads `<type>/<id>.json`, or `<type>/<locale>/<id>.json` for another language. The keys of the page's `html` map, such as `sections.2.body`, count the blocks as stored, so read them before you call this function. Rebuild the site when a shared record changes; the page itself does not change.

### Rendering a menu

A menu holds record IDs, so that a changed title or slug never breaks it ([ADR 0077](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0077-navigation-menus.md)). Your build looks the records up and builds the addresses. This function does it: `find(type, id)` returns the published record, or nothing when there is no such file, and `href(record)` is your own URL rule.

<!-- example: menu-js -->
```js
export function menuLinks(items = [], site) {
  const { locale, defaultLocale, find, href } = site;
  const text = (label) => (typeof label === "string" ? label : label?.[locale] ?? label?.[defaultLocale]);
  return items.flatMap((item) => {
    const children = menuLinks(item.children, site);
    const record = item.record && find(item.record.type, item.record.id);
    const label = text(item.label) ?? record?.data.title;
    // A page that is not public has no link; its item stays only as a heading for what is below it.
    if (!label || (item.record && !record && children.length === 0)) return [];
    return [{ label, href: item.url ?? (record ? href(record) : undefined), children }];
  });
}
```

The result is a list of `{label, href, children}`. An entry without `href` is a heading. In a snapshot, `find` reads `<type>/<id>.json`, or `<type>/<locale>/<id>.json` for another language. Rebuild the site when a linked page changes; its [change webhook](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0074-change-notification-webhooks.md) tells you.

## 4. Media: metadata, `assets` URLs and public static files

An `image` or `file` field (or `attrs.media` inside a rich-text image node) stores a **media record ID**, such as `01a1b2…`. The built-in `media` collection is included in snapshots and REST:

- Metadata for a published media item is in `media/<id>.json` under `data` (or `GET /api/v1/media/<id>`): `title`, `alt`, `filename`, `mime`, `bytes`, `width`, `height`, `focal_x`, `focal_y` and optional `crop_x`, `crop_y`, `crop_w`, `crop_h`. The `media/<id>.json` snapshot object also carries an `assets` entry for its own ID with the public file URL.
- **Only published media records are public.** Uploads start as drafts; the panel offers to publish referenced draft media together with a record, or you publish the media record first. Unpublished or trashed media never get public files in the snapshot and answer `404` on public API reads.

### Public media files in the snapshot (ADR 0069 — built)

When `--snapshot-dir` or `--snapshot-s3` is used on `umlaut serve`, umlaut materialises public media files directly into the public snapshot directory or bucket under **versioned** keys:

- `media/<id>/<version>/original.<ext>` — the original upload (`jpg`, `png`, `gif`, `webp`, `avif`, `svg`, `pdf`),
- `media/<id>/<version>/<preset>.webp` — each configured preset rendered as WebP with the published focal point and crop applied (built-in presets: `card` 800×600 cover, `large` 1600 wide scale-down, `thumb` 320×320; replaced by `UMLAUT_MEDIA_PRESETS` YAML). Non-raster files (SVG, PDF, AVIF) have `original` only.

`<version>` is the media record's `LastPublishedAt` Unix nanosecond timestamp, so replacing or recropping an image and republishing writes new keys instead of colliding with CloudFront/browser caches. Every JSON object whose published `data` references those media includes an `assets` map keyed by media ID (schema-validated in `contracts/snapshot/record.schema.json`, full details in [Snapshot format](../../reference/snapshot/)):

```json
{
  "data": { "title": "Team", "cover": "media-1" },
  "assets": {
    "media-1": {
      "url": "https://d123.cloudfront.net/media/media-1/1798470000000000000/large.webp",
      "width": 1600,
      "height": 1067,
      "alt": "Team",
      "mime": "image/png",
      "variants": {
        "original": { "url": "https://…/original.png", "width": 2400, "height": 1600 },
        "large": { "url": "https://…/large.webp", "width": 1600, "height": 1067 },
        "card": { "url": "https://…/card.webp", "width": 800, "height": 600 }
      }
    }
  }
}
```

Set `UMLAUT_SNAPSHOT_PUBLIC_URL` (or `--snapshot-public-url`) to the public snapshot base URL — on AWS `https://` plus the public-snapshot stack's `DistributionDomainName` output (pass it as the `SnapshotPublicUrl` parameter to `deploy/lambda.yaml`). With that set, all `assets` URLs and `<img src>` in pre-rendered `html` are absolute public CloudFront URLs, and visitors never hit the umlaut Lambda or editor server. Without `UMLAUT_SNAPSHOT_PUBLIC_URL`, URLs are root-relative `/media/...` (suitable when the same host serves the snapshot directory).

Static builder rules:

1. For an `image` or `file` field, look up the ID in `record.assets[id]`: use `asset.url` for the default image (and `asset.width`/`asset.height` for `width`/`height` attributes to avoid layout shift), `asset.variants.thumb.url` or other named presets from `asset.variants` when you want a specific size, and `asset.variants.original` for download links.
2. If `record.assets?.[id]` is absent, the media is not currently published — render your placeholder component rather than building a URL from the ID. Do **not** construct `/media/<id>/...` URLs against the editor server.
3. For rich text, `record.html` already contains public asset URLs and can be rendered directly. If you prefer walking `data` rich-text JSON with your own component mapper, resolve `attrs.media` via `record.assets[attrs.media]?.url` (or pick a variant from `.variants`).
4. On S3 the objects carry `Cache-Control: public, max-age=60`; versioned media keys mean a new image version is immediately fresh at a new URL, while record JSON, index and unpublish updates still have up to 60 seconds of edge/browser cache. Reconciliation (`SyncPublic`) cleans superseded `media/` versions from the public snapshot bucket.

## 5. Rich text JSON format and rendering it

Rich text is a ProseMirror/Tiptap-style JSON document: root `{"type":"doc","content":[…]}`, blocks with optional inline `content` and `marks`. The server validates it strictly and stores **no provider HTML and no scripts**.

Exact allowed node and mark types (extra keys are rejected by validation):

| `type` | Placement | Keys and `attrs` |
| --- | --- | --- |
| `doc` | root | `content`: block nodes |
| `paragraph` | block | `content`: inline nodes (optional) |
| `heading` | block | `attrs: {"level": 2\|3\|4}`, `content`: inline nodes |
| `bulletList`, `orderedList` | block | `content`: `listItem` nodes; `orderedList` may have `attrs: {"start": <positive integer>}` |
| `listItem` | list child | `content`: block nodes (typically one `paragraph`) |
| `blockquote` | block | `content`: block nodes |
| `text` | inline | `text`: string, optional `marks`: array of marks |
| `hardBreak` | inline | `{"type":"hardBreak"}` (only `type` key) |
| `image` | block | `attrs: {"media": "<media record id>", "alt"?: string, "caption"?: string}` — media ID, **not** a URL in the tree |
| `embed` | block | `attrs` object with string keys from `provider`, `id`, `hash`, `title`, `thumbnail` (`thumbnail` must be on the provider's image host; no arbitrary HTML) |
| `table` | block | optional `attrs: {"caption": string}`; `content` of `tableRow` (1–100 rows, equal width 1–20 cells); cells are `tableHeader` or `tableCell` whose `content` holds **paragraphs only**; `attrs.colspan`/`rowspan` if present must be `1` (no merged cells) |
| mark `bold`, `italic` | on `text` | `{"type":"bold"}` / `{"type":"italic"}` |
| mark `link` | on `text` | `{"type":"link","attrs":{"href":"https://…"}}` — validated destination (`http`/`https`/`mailto` per server link rules) |

For `embed` nodes:

- Video (`provider: "youtube"` or `"vimeo"`): `id` is the video ID (`hash` present for unlisted Vimeo). `title` and `thumbnail` are captured from the provider by the panel (API writes must supply the object themselves — the server does not fetch metadata on API write). A site can show `thumbnail` as a link and swap in an iframe on click: `https://www.youtube-nocookie.com/embed/{id}` or `https://player.vimeo.com/video/{id}?h={hash}`. Allow those hosts in your page's Content-Security-Policy `frame-src` if you add players.
- Map (`provider: "googlemaps"` or `"openstreetmap"`): `id` is `latitude,longitude,zoom` (or a search string for Google), `title` names the place. No provider is called by umlaut for maps. A site can render an iframe to `https://www.google.com/maps?q={id}&output=embed` (search string) or OpenStreetMap's embed URL (coordinates) — again subject to your CSP.

### Reference JavaScript renderer for the JSON tree (works today)

Use the `html` map from section 2 for ready-made HTML, or this dependency-free renderer when you want to render the JSON tree yourself with custom behaviour (for example progressive-enhanced players). It uses a `mediaUrl(id)` callback you supply and HTML-escapes all text and attribute values.

<!-- example: richtext-js -->
```js
const esc = (s = "") => String(s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]);

export function renderRichText(doc, { mediaUrl }) {
  const inlines = (nodes = []) => nodes.map((n) => {
    if (n.type === "hardBreak") return "<br>";
    let out = esc(n.text);
    for (const m of n.marks || []) {
      if (m.type === "bold") out = `<strong>${out}</strong>`;
      if (m.type === "italic") out = `<em>${out}</em>`;
      if (m.type === "link") out = `<a href="${esc(m.attrs.href)}">${out}</a>`;
    }
    return out;
  }).join("");

  const blocks = (nodes = []) => nodes.map((n) => {
    switch (n.type) {
      case "paragraph": return `<p>${inlines(n.content)}</p>`;
      case "heading": return `<h${n.attrs.level}>${inlines(n.content)}</h${n.attrs.level}>`;
      case "blockquote": return `<blockquote>${blocks(n.content)}</blockquote>`;
      case "bulletList": return `<ul>${n.content.map((i) => `<li>${blocks(i.content)}</li>`).join("")}</ul>`;
      case "orderedList": {
        const start = n.attrs?.start > 1 ? ` start="${n.attrs.start}"` : "";
        return `<ol${start}>${n.content.map((i) => `<li>${blocks(i.content)}</li>`).join("")}</ol>`;
      }
      case "image": {
        const a = n.attrs;
        const cap = a.caption ? `<figcaption>${esc(a.caption)}</figcaption>` : "";
        return `<figure><img src="${esc(mediaUrl(a.media))}" alt="${esc(a.alt || "")}">${cap}</figure>`;
      }
      case "table": {
        const cap = n.attrs?.caption ? `<caption>${esc(n.attrs.caption)}</caption>` : "";
        const rows = n.content.map((r) => `<tr>${r.content.map((c) => {
          const tag = c.type === "tableHeader" ? "th" : "td";
          const scope = tag === "th" ? ' scope="col"' : "";
          return `<${tag}${scope}>${blocks(c.content)}</${tag}>`;
        }).join("")}</tr>`).join("");
        return `<table>${cap}<tbody>${rows}</tbody></table>`;
      }
      case "embed": {
        const a = n.attrs;
        const img = a.thumbnail ? `<img src="${esc(a.thumbnail)}" alt="">` : "";
        return `<figure class="rich-embed" data-provider="${esc(a.provider)}" data-id="${esc(a.id)}">${img}<span>${esc(a.title || a.id)}</span></figure>`;
      }
      default: return "";
    }
  }).join("");

  return blocks(doc.content);
}
```

In Astro you pass it to `<div set:html={…} />` after defining `mediaUrl`:

```astro
---
// In an Astro page or component
import { renderRichText } from "../lib/richtext";
const { data, record } = Astro.props;
// Resolve image nodes through record.assets (public static URLs from ADR 0069):
const mediaUrl = (id) => Astro.props.record.assets?.[id]?.url ?? "";
---
<article>
  <h1>{data.title}</h1>
  {data.body && <div class="prose" set:html={renderRichText(data.body, { mediaUrl })} />}
</article>
```

For a Hugo site you can range over the JSON nodes in a partial template, or copy the pre-rendered `html` map into `safeHTML` (ADR 0075). Note that your site can also add click-to-play enhancement on `.rich-embed` elements — the markup above intentionally loads no third-party scripts or players by itself.

## 6. Preview drafts inside your site (works today)

Drafts never appear in snapshots or public API reads. To let editors click **Preview draft** in umlaut and see their unpublished changes rendered by your real templates:

1. In the model, set `preview_url` on a type (or `UMLAUT_PREVIEW_URL` globally for types without one), for example `https://site.example/preview?token={token}&type={type}&id={id}&locale={locale}` — must be an absolute URL containing `{token}`.
2. On umlaut, set `UMLAUT_PREVIEW_SECRET` (at least 32 bytes). **Preview draft** opens your `preview_url` with a signed token valid for **one hour**.
3. In your site project, add a server-side (SSR/endpoint) preview route that calls:
   `GET <umlaut>/api/v1/{type}/{id}/preview?token=<token>&locale=<locale>`.
   The token in the URL is the only credential (no admin token or cookie). It returns the draft as public readers would see it (hidden fields left out) and answers `404` if preview is disabled, expired or invalid. Call it from the **server side** of your site: the API does not send CORS headers to browser scripts. Render it with your normal components, bypassing static caches on that preview route.

See [API endpoints](../../reference/api-endpoints/) for the two preview routes in the generated endpoint list.
