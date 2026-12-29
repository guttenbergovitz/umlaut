# ADR 0077: Navigation menus as one tree in a field

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

Editors cannot change a site's main menu or footer without a developer. The first real site
(`umlaut-ic8`) needs menus in its snapshot (`umlaut-1ro.11`).

`documentation/product/editorial.md` section 8 has early rules: which menus exist is configuration, what
they contain is content; items link to a record or to an address; depth is limited; a linked record
cannot be deleted. It treats each item as something with a parent, and expects an endpoint that returns a
resolved tree. Two later facts matter:

- Publishing writes only the changed record to the public copy (ADR 0070). A menu that held the titles or
  addresses of its pages would go stale whenever one of those pages changed.
- Relations in the snapshot are record IDs. Sites already look them up in their build.

Today's fields are a poor substitute: a relation points to one type, a `url` field refuses `/contact`, and
groups and blocks do not nest to a tree.

The reference CMS first chose one record for each item and never built it. It later chose one tree in one
field (its ADR 0104).

## Options considered

### Option A: a `menu` field that holds the whole tree

- Benefits: a menu has one draft, one publication and one history. Cycles and orphans cannot exist.
  Permissions, approval, scheduling, trash, webhooks and the snapshot work as for any record.
- Costs and risks: a new field type and a tree editor. Two people editing one menu get the usual conflict.

### Option B: one record for each item

- Benefits: no new field type. A hierarchical vocabulary almost does it today.
- Costs and risks: moving a branch writes many records, and a site can receive half of a rebuilt menu.
  Order and depth need their own checks, and publishing a menu means publishing every item.

### Option C: a new top-level `menus:` section with its own endpoint

- Benefits: the shortest declaration.
- Costs and risks: permissions, revisions, publication, the snapshot and the panel each learn a new kind of
  thing, although a singleton already has all of them.

### What the snapshot holds (for option A)

1. **The stored tree, with record IDs.** One small write for each change. The site looks up each page, as it
   does for relations. Nothing goes stale.
2. **A finished tree with titles and slugs.** Easier to render, but publishing any page would have to find and
   rewrite every menu that uses it, in every language, and repair that when it fails.

## Decision

Option A, with the stored tree in the snapshot.

**Model.** A menu is usually a singleton. The field also works in a collection, for example one menu for each
campaign.

```yaml
collections:
  main_menu:
    name: Main menu
    singleton: true
    fields:
      items:
        type: menu
        to: [pages, articles]
        max_depth: 3
```

`to` lists the types an item may link to; without it items link only to addresses. A relation keeps its single
name in `to`. `max_depth` is 1 to 5, 3 when left out. `type: menu` is allowed only at the top level of a type,
not in groups or blocks, and cannot be `localized`.

**Value.** A list of items:

```json
[
  { "label": { "en": "Offer", "pl": "Oferta" },
    "record": { "type": "pages", "id": "01a1b2c3" },
    "children": [
      { "label": "Contact", "url": "/contact" }
    ] },
  { "label": "Company", "children": [] }
]
```

- An item has `record`, or `url`, or neither, never both. With neither it is a heading.
- `url` follows the link rules of rich text (ADR 0030): `http`, `https`, a path such as `/contact`, or a
  fragment. `mailto:` and `tel:` stay refused in both places.
- `label` is one text for every language, or a map from language to text that must include the default
  language. An item with `record` may leave it out; the site then shows the record's own title.
- `children` may be left out. A menu holds at most 200 items. Unknown keys are refused.

**Languages.** All languages share one tree and translate only labels, so the tree cannot drift apart. This is
an exception to ADR 0032, where a structure is translated as a whole. The label shown is the one for the
language, or else the default language's.

**Reading.** The API and the snapshot give the value as stored. There is no menu endpoint. A site finds a linked
record at `<type>/<id>.json`, or in its language folder, and builds the address itself, because umlaut does not
know a site's addresses. When that file does not exist, the record is not public: the site leaves the link out,
and keeps the item as a heading if it has a label and visible items below it.

**References.** Items join the existing reference check: a linked record must exist, must not be in the trash and
must be of a listed type. "Used in" shows the menu, and a record used in a menu cannot be trashed or deleted.
Unpublishing it is allowed.

**Panel.** A list indented by level. Buttons move an item up, down, in and out, and work with the keyboard and
on a phone. Links use the existing record picker. An item whose record is not public is marked. Dragging is a
separate later step.

## Consequences

- A changed title or slug never breaks a menu, and publishing a page never rewrites one.
- A site must rebuild when a linked page changes. The page's own webhook (ADR 0074) already says so.
- Every site needs a short function that turns the tree into links. The site guide gets a tested example, and
  `contracts/snapshot/` a golden file with a menu.
- `to` accepts a name or a list in the model contract; a relation still names exactly one.
- Lowering `max_depth` or shortening `to` counts as a breaking model change (ADR 0010).
- Section 8 of `editorial.md` follows this record: headings are allowed, there is no endpoint, and dragging
  comes later.

## Not included

- Items shown only in some languages. A language with a different menu gets its own singleton.
- Items that list records by themselves, such as every category.
- Icons, pictures, "open in a new tab" and other extra fields on an item.
