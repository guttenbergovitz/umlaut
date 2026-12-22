---
title: "Content model"
description: "Define collections and fields in YAML."
weight: 10
---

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
| `boolean` | yes or no |
| `select` | one of `options` |
| `date` | a calendar date |
| `datetime` | a date and time, in RFC 3339 and UTC |
| `slug` | a URL name; `max_length` limits it |
| `relation` | a record of the collection named in `to` (see [relations](../relations/)) |
| `group` | a set of fields kept together |
| `blocks` | an ordered list of typed entries |

Any field can be `required: true`. A `repeatable: true` field holds a list of values of its type; `max_items` caps
its length. A relation with `multiple: true` holds a list of records, and `filter` limits the choices (ADR 0024).

## Singletons

`singleton: true` gives a collection one record, which the panel edits directly. Use it for site settings.

## Changing the model

A change that would break stored records stops the server at start. Breaking changes include: removing a collection or a field; changing a field's type; a new required field; a tighter length limit or item cap; changing a relation's target, filter or `multiple`; changing `repeatable`; making a collection a singleton; removing a block type; and a new required field inside a group or block. Pass `--accept-schema-change` to start anyway (see [ADR 0010](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0010-schema-change-gate.md)).
