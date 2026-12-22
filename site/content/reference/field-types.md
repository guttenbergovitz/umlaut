---
title: "Field types"
description: "The field types a content model can declare, and what each one holds."
weight: 50
---

These are the types the schema accepts today. The full description of each option is in
[the content model](../../guide/content-model/).

| Type | Holds | Options |
| --- | --- | --- |
| `text` | one line of text | `required`, `max_length` |
| `textarea` | several lines of text | `required`, `max_length` |
| `number` | a number | `required` |
| `boolean` | true or false | `required` |
| `select` | one of a fixed list | `options` |
| `date` | a calendar date | `required` |
| `datetime` | a date and time, RFC 3339 in UTC | `required` |
| `slug` | a URL name | `required`, `max_length` |
| `relation` | a record of another type | `to` |
| `group` | a fixed set of fields kept together | nested `fields` |
| `blocks` | an ordered list of typed entries | `blocks` variants |

Types decided but not built yet: `richtext`, `table`, `image`, `file`, `collection`, `video`, `location`.
They appear in the [roadmap](../../roadmap/).
