---
title: "Content model"
description: "Define collections, fields, blocks, relations and access patterns in YAML."
weight: 10
aliases:
  - "/guide/content-model/"
---

Your content types live in one YAML file. You review it like code, the server validates every record against it, and on SQLite a breaking change stops the server at start. Define each type once; your external static site generator turns published records into pages.

**Use this when** you want a content model you can read, review and version.
**Not here** you want to design the model in a browser. The model is a file.

Pass the file with `--schema`. A complete working example is in [`contracts/content-types.example.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/contracts/content-types.example.yaml); the Docker demo model (`docker/demo/content-types.yaml`) exercises nearly every feature.

```yaml
collections:
  articles:
    name: Articles
    fields:
      title:
        type: text
        required: true
        max_length: 160
      status:
        type: select
        options: [draft, review, approved]
      author:
        type: relation
        to: authors
  settings:
    singleton: true
    fields:
      title:
        type: text
        required: true
```

## Field types

Every field type umlaut accepts:

| Type | Holds | Main options |
| --- | --- | --- |
| `text` | a line of text | `max_length`, `required` |
| `textarea` | several lines of text | `max_length`, `required` |
| `number` | a number | `min`, `max` |
| `integer` | a whole number | `min`, `max` |
| `boolean` | yes or no | `default` |
| `email` | one e-mail address | `max_length` |
| `url` | an absolute `http` or `https` URL | `max_length` |
| `select` | one option from `options` (or several with `multiple: true`) | `options` (strings or `{value, label}`), `multiple`, `max_items` |
| `date` | a calendar date (`YYYY-MM-DD`) | |
| `datetime` | date and time (RFC 3339, UTC) | |
| `slug` | a URL slug, unique per type (default locale) | `from` (source text field to auto-generate from), `max_length` |
| `richtext` | structured rich-text document (paragraphs, headings 2–4, lists, quote, link, images, tables, video and map embeds) | see [rich-text JSON](../../reference/field-types/) and [building a site](../building-a-site/) |
| `table` | one table value (a single-table rich-text document) | `cells` (`text`, `link`), `header` (`none`/`row`/`column`/`both`), `max_rows`, `max_columns`, `caption` |
| `video` | one YouTube or Vimeo video `{provider, id, hash?, title, thumbnail}` | |
| `image` | media library image ID | `multiple` (list of IDs), `max_items`, `accept` |
| `file` | media library file ID | `multiple`, `max_items`, `accept` |
| `relation` | a record of collection `to` (record ID) | `multiple` (list of IDs), `filter` (equality filter on target fields, ADR 0024) |
| `menu` | a navigation menu: a tree of labelled links (ADR 0077) | `to` (types an item may link to, a list), `max_depth` (1–5, default 3) |
| `group` | named set of `fields` — one object by default, or a list with `repeatable: true` | `fields`, `repeatable`, `max_items` |
| `blocks` | ordered list of typed block entries (`"type"` plus that block's fields flat on the object) | `repeatable: true` (**required** for `blocks`), `blocks` (map of block name → `{label, fields}`), `max_items` |

Universal and cross-type options:

- `required: true` marks a field required on write.
- `repeatable: true` turns most field types into a list (`blocks` always needs it; `group` becomes a list of objects; relations and media fields use `multiple: true` for lists of IDs instead). `max_items` caps list length.
- `default` fills a new record's omitted value on create (supported on `text`, `textarea`, `number`, `integer`, `email`, `url`, `boolean`, `date`, `datetime` and `select`, top-level non-repeatable). Clearing it in the panel leaves it empty; defaults never touch existing records.
- Inside a `group` or `blocks` entry you may use scalar types, `select`, `richtext`, `video` and `image`, `file` and `relation` (ADR 0060). A group or block cannot nest another `group` or `blocks`, or hold a `slug` or a `menu`; the key `"type"` is reserved on block entries. See [field types reference](../../reference/field-types/) for limits on nested fields.

## Collection options

| Key | Meaning |
| --- | --- |
| `name` | human-readable plural title shown in the sidebar and lists (defaults from the collection key) |
| `label` | how one record is named in pickers and links: a field name (e.g. `name`) or a pattern like `"{title} — {year}"` using `{field}` placeholders (labelable fields: text-like, number, date, datetime, select) |
| `icon` | sidebar icon name from the panel's icon set; unknown names are ignored (ADR 0068) |
| `singleton: true` | at most one record (e.g. site settings); no trash; REST `GET /api/v1/{type}/singleton` |
| `workflow: approval` | drafts can be published only after someone else with the `approve` right approves the saved revision (ADR 0067; see [admin panel](../../user-guide/admin-panel/)) |
| `seo: true` | adds optional `seo_title`, `seo_description`, `seo_canonical` and `seo_noindex` fields, folded under **Search engines** in the panel |
| `taxonomy: true`, `hierarchical: true` | a vocabulary of terms; `hierarchical` adds a `parent` field and refuses loops |
| `localisation` | `mode` (`shared`, `fields`, `document`), `fallback` and `public_fallback` — see [localisation](../../user-guide/localisation/) |
| `preview_url` | absolute URL with `{token}` (and optional `{type}`, `{id}`, `{locale}`) opened by **Preview draft** (ADR 0058) |
| `access_patterns`, `list` | declared list reads and page limits — below |

## Editor layout

Fields appear in the order written in YAML. Top-level layout options change only the panel — never stored data or the API:

- `label` and `help` set the caption and hint text; `hidden: true` hides a field from the form while keeping its stored value on save.
- `read_only: true` shows a field that nobody can change in the panel, the administrator included. Use it for a value that an import or another system writes through the API, such as a product number. Saving, translating and restoring an older version keep the present value; a copy of the record starts without it. A field that is also `required` and has no `default` means that new records can be created only through the API.
- `placement: sidebar` puts a field in the right-hand column beside the form.
- `tab: Name` places a field on a named editor tab (ADR 0061). Fields without `tab` sit on the first tab; tabs with validation errors show an error count.
- `section: Name` groups neighbouring fields with the same `section` name into a collapsible box (ADR 0066).

```yaml
      published_on: {type: date, label: Publication date, placement: sidebar}
```

## Taxonomies

`taxonomy: true` makes a collection a vocabulary of terms that other records reference with a `relation` field. A term is a normal record with fields, translations and SEO. With `hierarchical: true` terms form a tree (`parent` field added automatically, loops refused), and the panel displays paths like `Sport › News`.

```yaml
  categories:
    taxonomy: true
    hierarchical: true
    label: name
    fields:
      name: {type: text, required: true}
      cover: {type: image}
```

## Content used on many pages

A call to action or a notice that many pages show is a collection of its own, chosen through a `relation` in a block ([ADR 0079](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0079-reusable-content-is-a-record-chosen-in-a-block.md)). An editor changes the record once and publishes it; the pages stay as they are.

<!-- example: shared-model -->
```yaml
collections:
  ctas:
    name: Calls to action
    label: title
    fields: &cta
      title: {type: text, required: true}
      button: {type: text}
      address: {type: url}
  pages:
    name: Pages
    label: title
    fields:
      title: {type: text, required: true}
      sections:
        type: blocks
        repeatable: true
        blocks:
          cta:
            label: Call to action
            fields: *cta
          shared_cta:
            label: Shared call to action
            fields:
              item: {type: relation, to: ctas, required: true}
```

`cta` holds content of one page. `shared_cta` shows a record that other pages may use too. Both have the same fields: `&cta` names a set of fields and `*cta` repeats it. This is plain YAML and works for any fields in the file.

Publishing a page does not publish the records it shows. The panel marks a chosen record as **Not public** until it is published, and the site leaves its block out. [The site guide](../building-a-site/#rendering-content-shared-by-many-pages) has the function that reads the records.

## Preview in your site

```yaml
collections:
  articles:
    preview_url: "https://site.example/preview?token={token}&type={type}&id={id}&locale={locale}"
```

With `UMLAUT_PREVIEW_SECRET` set (at least 32 bytes), **Preview draft** in the panel opens that URL with a token valid for **one hour**. `UMLAUT_PREVIEW_URL` is the fallback for types without `preview_url`. The address must be absolute and contain `{token}`; `{type}`, `{id}` and `{locale}` are allowed in path or query, not in the host.

Your preview route calls `GET /api/v1/{type}/{id}/preview?token=…&locale=…` **from the server side** (the API sends no CORS headers) and renders the draft with your own components. The preview token is the only credential on that read route; hidden fields are removed. Unpublished media files are not served on public `/media/` URLs, so an unpublishing draft image only shows to editors through authenticated preview routes.

## Access patterns

Public and admin list reads go through declared access patterns (ADR 0052), not free `filter` or `sort` parameters.

`access_patterns` declares up to three named patterns per collection (each with `name`, plus `equal: [field, …]` for equality filters and/or `sort: field` with `direction: asc|desc`):

```yaml
    access_patterns:
      - {name: by_status, equal: [status]}
      - {name: latest, sort: publish_on, direction: desc}
    list:
      page_size: 20
      max_page_size: 100
      show: [status, publish_on]
```

- `equal` fields can be any scalar type except `textarea`, `group` or `blocks`. `sort` takes `text`, `number`, `integer`, `boolean`, `select`, `date`, `datetime` or `slug`.
- `list.page_size` defaults to 20 (max allowed is 100; `list.max_page_size` caps what callers may pass as `limit` within that ceiling — see ADR 0052). `list.show` sets columns shown in the panel's list.
- Every collection also has the implicit `all` pattern (ordered by ID). A pattern cannot be named `all`, and a singleton declares none.

## Changing the model

Breaking changes are diffed against the previously applied model at start:

- removing a collection or field; changing a field's type;
- adding a new required field (at top level or inside a group/block);
- tightening `max_length` or `max_items`; changing relation `to`, `filter` or `multiple`; changing `repeatable`;
- removing a type from a menu's `to` or lowering its `max_depth`;
- turning a collection into a singleton; removing a block type.

**Backend scope:** this startup schema gate runs on **SQLite (`--db`)** and **DynamoDB (`--dynamodb-prefix`)** (ADRs 0010 and 0071). It does not run in in-memory mode (no baseline store). On DynamoDB the baseline YAML lives in the `<prefix>_identity` table and is written only after server assembly succeeds; use `umlaut schema apply` from CI/release credentials to provision tables/GSIs and save the baseline. Pass `--accept-schema-change` (or set `UMLAUT_ACCEPT_SCHEMA_CHANGE=true`, on Lambda via stack parameter `AcceptSchemaChange`) to start anyway after checking data impact.
