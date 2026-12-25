---
title: "Content model"
description: "Define collections and fields in YAML."
weight: 10
aliases:
  - "/guide/content-model/"
---

Your content types live in one YAML file. You review it like code, the server checks every record against it, and a change that would break stored data stops the server at start. Define each type once; your build turns the records into pages.

**Use this when** you want a content model you can read, review and version.
**Not here** you want to design the model in a browser. The model is a file.

The content model is a YAML file passed with `--schema`. Each collection has a name, its fields and optional flags. The format is fixed by [ADR 0004](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0004-content-types-in-yaml.md); a complete example is in `contracts/content-types.example.yaml`.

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

| Type | Holds |
| --- | --- |
| `text` | a line of text; `max_length` limits it |
| `textarea` | several lines of text; `max_length` limits it |
| `number` | a number |
| `integer` | a whole number |
| `email` | one email address; `max_length` limits it |
| `url` | an absolute `http` or `https` address; `max_length` limits it |
| `boolean` | yes or no |
| `select` | one of `options`; with `multiple: true`, a list of distinct ones |
| `date` | a calendar date |
| `datetime` | a date and time, in RFC 3339 and UTC |
| `slug` | a URL name; `max_length` limits it |
| `relation` | a record of the collection named in `to` (see [relations](../../user-guide/relations/)) |
| `group` | a set of fields kept together |
| `blocks` | an ordered list of typed entries |

Any field can be `required: true`. A `repeatable: true` field holds a list of values of its type; `max_items` caps
its length. A relation with `multiple: true` holds a list of records, and `filter` limits the choices (ADR 0024).

## Editor layout

The record editor shows fields in the order the file writes them. `placement: sidebar` on a field moves it
beside the form, which suits settings such as a date, a category or an author. The fields of `seo: true`
fold into a **Search engines** section.

```yaml
      published_on: {type: date, label: Publication date, placement: sidebar}
```

## Taxonomies

`taxonomy: true` makes a collection a vocabulary of terms that other records refer to through a `relation`
field. A term is an ordinary record, so it can have any fields, translations and SEO.

With `hierarchical: true` the terms form a tree. A `parent` field is added by itself, loops are refused, and
the panel names a term by its path, such as `Sport › News`.

```yaml
categories:
  taxonomy: true
  hierarchical: true
  label: name
  fields:
    name: {type: text, required: true}
    cover: {type: image}
articles:
  fields:
    categories: {type: relation, to: categories, multiple: true}
```

## Singletons

`singleton: true` gives a collection one record, which the panel edits directly. Use it for site settings.

## Preview in your site

```yaml
collections:
  articles:
    preview_url: "https://site.example/preview?token={token}&type={type}&id={id}&locale={locale}"
```

With `UMLAUT_PREVIEW_SECRET` set, **Preview draft** in the panel opens this address with a token valid for
an hour (ADR 0058). `UMLAUT_PREVIEW_URL` is the fallback for types without one. The address must be absolute,
must contain `{token}`, and may use `{type}`, `{id}` and `{locale}` outside the host.

Your preview route reads the draft from
`GET /api/v1/{type}/{id}/preview?token=…&locale=…` and renders it. Call it from the server side of the
site: the API sends no CORS headers. Files that are still drafts are not served to the public, so a new
picture shows only after it is published.

## Access patterns

A list reads through a pattern, and a pattern is declared in the model (ADR 0052). `access_patterns` gives up to three; each names one or more fields to filter by equality (`equal`) or one field to order by (`sort`, with `direction: asc` or `desc`). The `equal` fields can be any field type except a textarea, group or blocks; `sort` takes a text, number, boolean, select, date, datetime or slug field. A pattern cannot be named `all`, which every collection has already.

```yaml
collections:
  articles:
    fields:
      status: {type: select, options: [draft, live]}
      published_at: {type: datetime}
    access_patterns:
      - {name: by_status, equal: [status]}
      - {name: latest, sort: published_at, direction: desc}
    list:
      page_size: 20
      max_page_size: 100
      show: [status, published_at]
```

A collection with no pattern still lists through `all`. `list` sets the page size (20 by default, at most 100) and the fields shown in a list row. A singleton declares no patterns.

## Changing the model

A change that would break stored records stops the server at start. Breaking changes include: removing a collection or a field; changing a field's type; a new required field; a tighter length limit or item cap; changing a relation's target, filter or `multiple`; changing `repeatable`; making a collection a singleton; removing a block type; and a new required field inside a group or block. Pass `--accept-schema-change` to start anyway (see [ADR 0010](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0010-schema-change-gate.md)).
