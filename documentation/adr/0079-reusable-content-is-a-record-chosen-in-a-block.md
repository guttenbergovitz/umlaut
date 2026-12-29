# ADR 0079: Reusable content is a record chosen in a block

- **Status:** Proposed
- **Date:** 2026-12-29

## Context

A call to action, a contact box or a notice often appears on many pages. An editor wants to write it once and change
it in one place (`umlaut-qah.17`).

The reference CMS has a separate `components` section in its model for this. A page's block list may then hold an
entry with its own data, or an entry with the ID of a component record.

umlaut already has most of the parts. Since ADR 0060 a block may hold a relation, so a page can point at a record of
any type:

- The picker inside a block searches records, and creates or edits one in a drawer without leaving the page.
- The chosen record has its own draft, publication, history, schedule, translations and permissions.
- "Used in" lists the pages, and a record in use cannot be trashed or deleted.
- Publishing the record writes only its own file. No page changes, because pages hold only its ID (ADR 0070).

What is missing:

- Nothing in the documentation or the example model shows that this is how to reuse content.
- The picker does not say that a chosen record is not public. The editor publishes the page and the box is absent
  from the site, with no hint why.
- A site needs a function that finds the chosen records. The guide only describes it in words.

A related wish is to declare a set of **fields** once and use it in several places. That is about the model file, not
about content. It already works with standard YAML: an anchor (`fields: &cta`) and an alias (`fields: *cta`).

## Options considered

### Option A: an ordinary type, chosen through a relation in a block

- Benefits: no new idea in the model, the API, the snapshot or the panel. Existing models can do it today.
- Costs and risks: a page that needs both a shared and a one-off box declares two blocks. In the data the ID sits in a
  field of the block, so a site must know which blocks to look up.

### Option B: a `components` section and blocks that hold a reference

- Benefits: one block name can hold either its own data or a reference. This is the model of the reference CMS.
- Costs and risks: a second kind of type beside collections, and a second kind of block entry. Validation, the JSON
  Schema, model changes, references, the snapshot and the block editor each learn both, for a result that option A
  gives already.

### Option C: copy the shared content into each page when it is published

- Benefits: a site reads one file and looks nothing up.
- Costs and risks: changing one box must find and rewrite every page that uses it, in every language, and repair that
  when it fails. ADR 0077 refused the same for menus.

## Decision

Option A.

**Model.** Nothing new. A reusable piece of content is a collection. A page uses it through a relation in a block:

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
    fields:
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

`cta` belongs to one page. `shared_cta` shows a record that other pages may use too.

**Panel.** A picker marks a chosen record that is not public with "Not public", as the menu editor does. This applies
to every relation, not only those in blocks. Publishing a page does not publish the chosen records: they may need
another person's approval, and other pages use them too.

**Reading.** The API and the snapshot keep giving the ID. A site looks the record up at `<type>/<id>.json`, or in its
language folder, where the record's own language rules already apply. When the file does not exist, the record is not
public and the site leaves the block out.

**Documentation.** The model guide shows the pattern and the YAML anchor. The site guide gets a tested function that
replaces a chosen ID with its record. The example model gets a shared block.

## Consequences

- An editor changes a shared box once and publishes it. Pages are not published again.
- A site must rebuild when a shared record changes. The record's own webhook (ADR 0074) already says so.
- The line "Reusable content components" in `parity.md` is done when the mark, the examples and the guides are.
- If real projects need one block that is either shared or not, option B can still be added. Data written under
  option A stays valid.

## Not included

- Turning a one-off block into a shared record, or back, with a button.
- Overriding part of a shared record on one page.
- Shared records that hold other shared records. A relation in the shared type works, but a site looks it up itself.
- A model split across several files.
