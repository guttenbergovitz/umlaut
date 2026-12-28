# ADR 0075: Snapshot delivery contract and rich-text HTML map

- **Status:** Proposed
- **Date:** 2026-12-28

This proposal defines the boundary between umlaut and external static site generators (Astro, Hugo,
Eleventy, Next static export, or custom builders). It takes effect only when the owner changes the
status to `Accepted` (owner gate `umlaut-hra`; implementation task `umlaut-8wq`). It complements ADR
0051 (headless, static public plane), ADR 0002 (contract-first) and ADR 0069 (public media on the
static snapshot plane).

## Context

umlaut is headless and deliberately ships no public themes and renders no public site pages (ADR 0051).
A customer site's HTML, component layout, CSS, URL routing and build pipeline belong to an external
framework project. umlaut's responsibility is to hand that builder **published data and public asset
URLs in a complete, documented, tested format**.

Today:

- REST has a machine-checked contract (`contracts/openapi.yaml`, ADR 0021) and JSON Schema per type,
  but **the snapshot file format has no schema or golden contract in `contracts/`**. It is defined
  implicitly by `internal/snapshot/snapshot.go` and a README of `examples/static-site`.
- `manifest.json` has `generated_at` and `types`, with **no format version field** — external builders
  cannot tell a pre-1.0 snapshot format change from an unchanged build.
- Rich-text fields in `data` are ProseMirror-like trees (`{"type":"doc","content":[...]}`). umlaut
  already has a validating, safe HTML renderer (`richtext.RenderHTML`, `internal/richtext/richtext.go:57`),
  but only uses it internally (translation preview and revision diffs). Every external builder must
  currently reimplement a renderer for every node type (including tables and embeds) and keep it in
  sync as node types evolve. Meanwhile `examples/static-site` renders fields as a `<dl>` with JSON
  strings, which documents still cite as a model of SSG integration.

## Options considered

### Rich-text delivery in snapshot

#### Option A: Structured JSON only, plus documentation of every node and `attrs` key

Keep `data` unchanged and publish a complete spec of node/attrs shapes.

- Benefits: purest separation; umlaut never emits HTML at all.
- Costs and risks: every Astro/Hugo project must build and maintain the same JSON-to-HTML walker for
  paragraphs, marks, lists, tables (`tableHeader`/`tableCell` with paragraph-only content), images and
  embeds. Adding a new node type in umlaut silently breaks or omits content on already-integrated sites
  until each site updates its renderer.

#### Option B: Keep structured JSON in `data` AND add a parallel `html` map in snapshot records (recommended)

`data` keeps the exact existing field values (so existing consumers and field semantics are untouched).
Snapshot record objects gain an `html` object mapping **rich-text field paths to pre-rendered,
sanitised HTML strings produced by `richtext.RenderHTML`**.

- Benefits:
  - A simple site drops `{{ .html.body | safeHTML }}` (Hugo) or `<Fragment set:html={html.body} />`
    (Astro) and styles semantic tags in its own CSS — zero custom AST walker needed.
  - Advanced consumers can still render from `data` JSON (interactive embeds, custom nodes).
  - `RenderHTML` already validates against the ADR 0030/0031 subset, escapes attributes and never
    embeds provider HTML (links/pictures with provider URLs only), so HTML injection risk is bounded
    by existing tests; CSP on the external site still governs iframe/player loads.
  - New rich-text nodes become renderable by default as soon as `RenderHTML` supports them.
- Costs and risks: snapshot objects grow (rich-text content stored as both JSON and HTML); nested
  rich-text fields inside groups/blocks/translations need an unambiguous path key convention; external
  site CSP must still be configured for video/map providers per ADR 0062 (ADR explains the node shapes).

### Contract enforcement

- **Machine-checked schemas + golden fixtures in `contracts/snapshot/`** (recommended, mirrors ADR 0002
  and the OpenAPI contract tests): JSON Schema for record objects, `index.json` and `manifest.json`,
  plus golden JSON example files representing real publisher output (with fixed clock) asserted byte-
  or structure-equal by Go tests so `contracts/` and `internal/snapshot` cannot drift.
- Hand-written Markdown table of file names only — drifts (this is how REST route tables and ADR lists
  drifted on the documentation site).

## Decision

Proposed: **Option B for rich text and machine-checked contracts for the snapshot format.**

1. **Ownership boundary (unchanged ADR 0051):** umlaut does not build consumer site themes, block
   layout templates or HTML page routing, and does not run external SSG builds. Block (`blocks`) and
   group values stay structured data in `data` for the external SSG's own components (an Astro project
   maps each entry's `type` to its own component). Rich text additionally gets pre-rendered HTML as
   described in point 3.
2. **Snapshot delivery contract in `contracts/snapshot/` (contract commit first, ADR 0002):**
   - JSON Schemas for a published record object, `<type>/index.json` and `manifest.json`, and golden
     example JSON files validated and produced (at a fixed clock) by tests against `internal/snapshot`.
   - Documented object layout (unchanged paths unless stated): `<type>/<id>.json` (`{"id","type","data",...}`
     with optional `"html"` and `"locale"` on locale objects), `<type>/<id>.md`, `<type>/index.json` (`{"type","count","ids"}` with `ids` sorted ascending by ID), `manifest.json`
     (`{"snapshot_version":1,"generated_at","types"}`), `llms.txt` and locale objects under
     `<type>/<locale>/<id>.json` (and `<type>/<locale>/index.json` **only if** implemented — check current
     behaviour before documenting: today `index.json` is per type, not per locale; state exact truth in
     the schema). Document also how localised per-locale JSON files relate to `<type>/index.json` IDs.
   - Add `"snapshot_version": 1` to `manifest.json`. Consumers that do not recognise the field ignore
     it (JSON objects are open to additive keys for consumers); breaking snapshot changes increment
     `snapshot_version` and are noted in `CHANGELOG.md` and release docs.
   - Public media representation in `data`/`html` aligns with ADR 0069 once both are Accepted: rendered
     HTML from `RenderHTML` and asset metadata must reference public snapshot/CloudFront URLs rather
     than editor Function URL `/media/...` addresses. Coordinate interface between `umlaut-8wq` and
     `umlaut-ic8.2` so rich-text `<img>` URLs and media asset URLs follow one rule. Until ADR 0069 lands,
     document that `/media/...` URLs point at the umlaut server (or its configured public origin).
3. **`html` map shape and keys:**
   - Added to snapshot record JSON objects as `"html": { "<path>": "<sanitised HTML string>" }` (omitted
     or `{}` when the record has no rich-text fields — choose omit-empty or empty-object consistently
     and pin in JSON Schema; recommendation: omit `"html"` when there are zero rich-text fields, and
     include only fields present in the record's resolved data for that locale).
   - Keys are deterministic field paths in written field order semantics: top-level rich-text field
     `body` → key `"body"`; a single group `hero` with rich-text field `text` → key `"hero.text"`; an
     item of a blocks field `sections` at 0-based index `i` of block kind `story` with rich-text field
     `body` → key `"sections.<i>.body"` (block `type` itself is already in `data`, so path need not
     repeat block type; 0-based indices into the exact `data` array make lookup trivial in JS/TS).
     Locale objects carry `html` for that locale's resolved `data`.
   - HTML comes solely from `richtext.RenderHTML` (never hand-concatenated in snapshot code). Note that
     `RenderHTML` currently hardcodes root-relative image URLs `/media/<id>/large.webp` and link-fallback
     embed cards (`<figure class="rich-embed">`): add a small media-URL resolver option to `RenderHTML`
     (defaulting to current `/media/<id>/large.webp` for existing callers) so snapshot HTML can emit public
     static media URLs from ADR 0069, and apply the same resolver consistently in `html` output for locales.
     If a
     stored rich-text value fails `RenderHTML` (e.g. legacy record predating a tightened rule),
     publication/validation path behaviour is explicit: normal validated writes already pass
     `RenderHTML`'s validator, so `Sync` treats a render error as a sync error surfaced like other
     `ErrPublicCopy`/dirty-sync failures (or omits entry with logged error — pin in implementation
     tests; recommendation: fail the item's sync and keep dirty marker so it is retried rather than
     publishing half-rendered HTML).
4. **Consumer guidance (docs, not product code):** publish on the documentation site a precise
   reference for both handoff paths — reading the snapshot files (including how to build URL slugs and
   lists from records, how relations are IDs, and how media resolves today vs after ADR 0069) and
   reading the REST API during a static build on CI (permitted and does not put umlaut on the public
   visitor path). Provide short example snippets for Astro/Hugo in documentation, and keep
   `examples/static-site` labelled as a minimal format smoke-test reader rather than a site theme.

## Consequences

- Contract files in `contracts/snapshot/` are added in their own commit(s) before code (ADR 0002),
  and `Taskfile.yml` / Go tests verify them (no developer tools added to `go.mod`).
- `manifest.json` gains `snapshot_version` (additive). Snapshot record JSON gains optional `html`
  (additive for JSON readers). `data` is unchanged.
- Snapshot object size increases for rich-text pages (JSON tree + HTML string); accepted as a trade-off
  for zero per-project AST renderer maintenance. (Compression is left to S3/CloudFront and local sync.)
- Follow-up: owner decision bead `umlaut-hra`; implementation bead `umlaut-8wq` (P2, blocked by
  `umlaut-hra`). Update `site/content/developer-guide/` to switch rich-text/media guidance from current
  state to shipped state when implemented.
