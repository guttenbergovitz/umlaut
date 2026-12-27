---
title: "Field types"
description: "The field types a content model can declare, and what each one holds."
weight: 50
---

These are the types the schema accepts today. The full description of each option is in
[the content model](../../developer-guide/content-model/).

| Type | Holds | Options |
| --- | --- | --- |
| `text` | one line of text | `required`, `max_length`, `repeatable`, `max_items` |
| `textarea` | several lines of text | `required`, `max_length`, `repeatable`, `max_items` |
| `number` | a number | `required`, `repeatable`, `max_items` |
| `boolean` | true or false | `required` |
| `integer` | a whole number | `required`, `repeatable`, `max_items` |
| `email` | one e-mail address | `required`, `repeatable`, `max_items` |
| `url` | an absolute http or https address | `required`, `repeatable`, `max_items` |
| `select` | one of a fixed list, or several with `multiple` | `options`, `multiple`, `repeatable`, `max_items` |
| `date` | a calendar date | `required`, `repeatable`, `max_items` |
| `datetime` | a date and time, RFC 3339 in UTC | `required`, `repeatable`, `max_items` |
| `slug` | a URL name, unique among the records of its type | `required`, `max_length`, `from` (the text field it is generated from) |
| `relation` | a record of another type | `to`, `multiple`, `filter` |
| `richtext` | formatted text as a validated document | `required` |
| `image` | an image from the media library | `required`, `multiple` |
| `file` | any file from the media library | `required`, `multiple` |
| `group` | a fixed set of fields kept together: one set, or a list with `repeatable` | `fields`, `repeatable`, `max_items` |
| `blocks` | an ordered list of typed entries | `blocks` (each with its own `fields`), `max_items` |

A group or block holds the plain types, `select`, and since ADR 0060 also `image`, `file` and `relation` (with
`to`, `filter` and `multiple`). It cannot hold another group or blocks, or a `slug`. A record used inside a
section cannot be deleted. A role that may not read one of the referenced types sees the whole section
read-only. A record is searched by name there; **New** and
**Edit** beside it open the record in a side panel.

Without `repeatable` a group holds one object. The panel does not store one that is left empty, and its
required fields apply only when it is filled in.

## Rich text

A document of paragraphs, headings (levels 2 to 4), lists, quotes, links, images from the media library and
tables. A table has 1 to 100 rows of 1 to 20 cells, all rows equally wide, with an optional caption. Cells
hold paragraphs; they are not merged, and a table cannot hold another table. The API returns the document as
JSON, so a site that shows it handles the `table`, `tableRow`, `tableHeader` and `tableCell` nodes.

## Layout in the panel

`label` and `help` caption a field, and `hidden: true` keeps it off the form. On a top-level field
`placement: sidebar` puts it beside the form and `tab: Name` puts it on a tab. Fields without a tab are on a
first tab, "Content". Layout does not change stored data or the API.

Under [ADR 0053](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0053-scope-trim-and-no-embedded-bbolt-cache.md),
niche types such as `table`, `video`, and geocoded `location` are out of scope unless a concrete need
justifies a separate ADR.
