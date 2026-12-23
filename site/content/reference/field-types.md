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
| `select` | one of a fixed list | `options`, `repeatable`, `max_items` |
| `date` | a calendar date | `required`, `repeatable`, `max_items` |
| `datetime` | a date and time, RFC 3339 in UTC | `required`, `repeatable`, `max_items` |
| `slug` | a URL name, unique among the records of its type | `required`, `max_length`, `from` (the text field it is generated from) |
| `relation` | a record of another type | `to`, `multiple`, `filter` |
| `group` | a fixed set of fields kept together | `fields` |
| `blocks` | an ordered list of typed entries | `blocks` (each with its own `fields`), `max_items` |

Types decided but not built yet: `richtext`, `table`, `image`, `file`, `collection`, `video`, `location`.
They appear in the [roadmap](../../roadmap/).
