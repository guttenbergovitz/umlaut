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
| `slug` | a URL name, unique among the records of its type | `required`, `max_length`, `from` (the text field it is generated from; a generated slug is cut to `max_length`) |
| `relation` | a record of another type | `to`, `multiple`, `filter` |
| `richtext` | formatted text as a validated document | `required` |
| `table` | one table | `required`, `cells`, `header`, `max_rows`, `max_columns`, `caption` |
| `image` | an image from the media library | `required`, `multiple` |
| `file` | any file from the media library | `required`, `multiple` |
| `menu` | a navigation menu, a tree of links | `required`, `to`, `max_depth` |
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

A document of paragraphs, headings (levels 2 to 4), lists, quotes, links, images from the media library,
tables, YouTube or Vimeo videos and maps. A table has 1 to 100 rows of 1 to 20 cells, all rows equally wide, with an
optional caption. Cells hold paragraphs; they are not merged, and a table cannot hold another table. The API returns the document as
JSON, so a site that shows it handles the `table`, `tableRow`, `tableHeader` and `tableCell` nodes.

A video is an `embed` node with `provider` (`youtube` or `vimeo`), `id`, for unlisted Vimeo videos `hash`, and
the `title` and `thumbnail` the provider gave. No provider HTML is stored. A site shows the picture as a link and,
if it wants a player, swaps one in on click: `https://www.youtube-nocookie.com/embed/{id}` or
`https://player.vimeo.com/video/{id}?h={hash}`. The pictures are served by the provider, so a reader's browser
contacts it; say so in the site's privacy notice.

A map is the same node with `provider` `googlemaps` or `openstreetmap`. Its `id` is `latitude,longitude,zoom`,
or for Google the words searched for, and `title` is the place the link named. The link is only read: no map
provider is asked, and there is no picture. A site that wants a map on the page builds it from the id, for
example `https://www.google.com/maps?q={id}&output=embed` for words, or OpenStreetMap's `export/embed.html`
for coordinates. The rendered HTML is a link.

## Video

`type: video` holds one YouTube or Vimeo video, on its own or inside a group or a page section. The editor pastes
a link. The stored value is the same as the `embed` node in rich text has:
`{"provider": "youtube", "id": "…", "title": "…", "thumbnail": "…"}`, with `hash` for unlisted Vimeo videos. The
panel asks the provider for the title and picture when the video changes. A write through the API sends the object;
no title is fetched for it.

## Menu

```yaml
main_menu:
  name: Main menu
  singleton: true
  fields:
    items: {type: menu, to: [pages, articles], max_depth: 3}
```

Each item has a `label` and at most one link: `record` with a `type` from `to` and an `id`, or `url`. A `url` is
`http`, `https`, a path such as `/contact`, or a fragment; `mailto:` and `tel:` are refused. An item without a link
is a heading. `children` holds the items below it. An item with a `record` may leave out its label, and the site
then shows the record's title.

`label` is one text for all languages, or an object such as `{"en": "Offer", "pl": "Oferta"}` that includes the
default language. All languages share one tree, so the field cannot be `localized`. A menu holds at most 200 items
and stands at the top level of a type, not in a group or block.

A record used in a menu cannot be deleted or moved to the trash. It can be unpublished; a site then leaves its link
out. The API and the snapshot return the menu as stored, and
[Build a site with umlaut](../../developer-guide/building-a-site/) has the function that turns it into links.

## Table

```yaml
prices:
  type: table
  cells: [text, link]   # default: text only
  header: row           # none (default), row, column or both
  max_rows: 50          # at most 100
  max_columns: 6        # at most 20
  caption: true
```

The value is a rich text document with a single `table` node. The header cells must be where `header` says; the
panel keeps them there as rows and columns are added or removed. Cells hold text, bold, italic and, if `cells`
says so, links. Pictures in cells are not supported. A table may sit inside a group or a block.

## Select options

```yaml
channels:
  type: select
  multiple: true
  max_items: 2
  options:
    - {value: web, label: Website}
    - newsletter
```

An option is written as its value, or as `value` and `label`. Records store and the API returns the value; the panel
shows the label. A label can change freely, a value cannot without migrating the records that hold it. `max_items`
limits how many options a `multiple` select takes. Public forms offer and show values.

## Files and images

```yaml
attachments:
  type: file
  multiple: true
  max_items: 3
  accept: [pdf]
```

`accept` lists formats: `jpg`, `png`, `gif`, `webp`, `avif`, `svg`, `pdf`; an `image` field takes all but `pdf`.
Without it a field takes any file of its kind. `max_items` limits a `multiple` field. The picker offers only what the
field accepts, and a save that names anything else is refused. Records saved before a rule was added are checked the
next time they are saved.

## Defaults and limits

```yaml
stars:
  type: integer
  default: 3
  min: 1
  max: 5
```

`default` works on `text`, `textarea`, `number`, `integer`, `email`, `url`, `boolean`, `date`, `datetime` and
`select`, on a top-level field that is not repeatable. Write a date in quotes. The API gives it to a new record that
leaves the field out; a new form in the panel shows it, and a field the editor clears stays empty. Records that
already exist are not changed. `min` and `max` bound `number` and `integer`, inside groups and blocks too.

## Layout in the panel

`label` and `help` caption a field, and `hidden: true` keeps it off the form. `read_only: true` shows a
top-level field that only the API can change; it cannot be combined with `hidden`. On a top-level field
`placement: sidebar` puts it beside the form and `tab: Name` puts it on a tab. Fields without a tab are on a
first tab, "Content". `section: Name` boxes neighbouring fields of the same name; the editor can fold the box.
Layout does not change stored data or the API.

There are no `location` or JSON field types
([ADR 0053](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0053-scope-trim-and-no-embedded-bbolt-cache.md)).
Tables and videos are also available inside rich text, and maps only there.
