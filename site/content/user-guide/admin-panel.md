---
title: "Admin panel"
description: "Sign in, find records, edit them, publish, and recover earlier versions."
weight: 20
aliases:
  - "/guide/admin-panel/"
---

Editors change content here. Nobody needs a deploy, a theme or a plugin to fix a typo or publish a page. Drafts stay private until someone publishes them.

**Use this when** your team edits content for one or more sites.
**Not here** you lay out pages visually. The panel edits fields; your build turns them into pages.

Sign in at `/admin/login`. The panel lists the collections in the content model. Each list has:

- the access pattern to list through, and the filter fields that pattern names. A list has no free sort (ADR 0052);
- bulk publish, unpublish and move to trash for the selected records;
- a **Trash** link;
- a **New record** button when your role may create records;
- a next-page link, because lists are paged by cursor.

## Editing

A record has a draft and a published state. Saving keeps your changes as the draft. Visitors keep seeing the version published last until you publish again. **Publish** makes the draft public; **Unpublish** hides it; **Discard** drops the draft and returns to the published version.

If someone else saves after you opened the record, **Save**, **Publish**, **Unpublish**, **Discard** and **Restore** (from the Revisions page) refuse to apply over their newer draft. On a refused **Save**, what you typed stays in the form and saving again from that form intentionally replaces the newer draft. A refused Publish, Unpublish, Discard or Restore takes you back to the current record with a notice to read it again.

The panel needs JavaScript to choose records and files and to edit formatted text and tables. Without it the form says
so, and saving keeps those fields as they are.

A page built from sections shows one line per section, with its type and first words; select it to open it.
**Add …** puts a new section of that type at the end. **↑** and **↓** in a section's line move it, open or not.
**Duplicate** and **Remove** are inside the open section. None of this is stored until you save.

A list of chosen records, such as the articles of a section, has one row for each: **Add** puts a row at the
end, you search it by name, and **Up**, **Down** and **Remove** order the list. The page shows them in that order.

A long form may be split into tabs. A tab says how many errors it holds, or that something required on it is
empty.

**Table** in the text toolbar inserts a table. With the cursor in it, a second bar adds and removes rows and
columns, turns header rows and columns on and off, and holds the caption. **Tab** moves to the next cell. In
pasted tables, headings and lists inside cells become plain paragraphs and merged cells are split.

**↑** and **↓** move the paragraph, list, table or card the cursor is in. A picture or video card can also be
dragged.

**Video** and **Map** each ask for a link. A YouTube or Vimeo video goes into the text with its picture and title; the server
needs to reach the provider for those, and without it the video is added by its link alone. A Google Maps or
OpenStreetMap address from the browser's address bar goes in as a map card. Short share links such as
`maps.app.goo.gl` are refused.

**API JSON** on a record shows what the API answers for it: the draft, as your account gets it, and the public
version, as a site without a sign-in gets it.

The **×** beside **Publishing** closes the right column, to give the text the whole width; **Show publishing**
brings it back. The panel remembers the choice in that browser.

## Approval before publishing

A content type with `workflow: approval` in the model is published only once someone else has approved it.

1. Write and **Save**, then **Ask for review**.
2. A reviewer finds it under **Waiting for review** on the dashboard, reads it, and chooses **Approve**, or writes a
   reason and chooses **Reject**.
3. Someone with the publish right chooses **Publish**.

An approval covers the saved text it was given for. Any change makes the record a draft again. You cannot approve your
own change or your own request, so a project needs at least two accounts. Administrators may approve; other roles
need the `approve` right for the type, set under Roles. No e-mail is sent. The API refuses to publish an unapproved
draft of such a type.

A **menu** field lists the items of a site menu, each level set in from the one above. **Add item** puts one at the
end, and **Add item after this** next to another. Open an item to write its label, in each language, and to choose
what it links to: a record, an address, or nothing for a heading. **↑** and **↓** move an item among its neighbours,
**→** puts it under the item above and **←** brings it out again; what is below an item goes with it. **Not public**
marks a link to a record that is not published, which visitors do not get. Nothing changes until you save, and
visitors see the menu once it is published.

A **video** field takes a YouTube or Vimeo link. After saving it shows the video's address in the provider's
usual form.

Fields a record cannot be saved without are marked **(required)**. When a save is refused, the list at the top
links to each field, and its section is open with the message at the field.

**Not public** beside a chosen record means that visitors cannot see it yet. Publishing the page does not publish that
record: open it and publish it too. Text that many pages share is one such record, so a change to it shows on all of them.

**Used in** lists the records that refer to this one. A record or file that is used — in a draft, on the public
site or in a translation — cannot be deleted or moved to the trash.

**Move to trash** takes a record off the public site and out of lists and pickers. The list's **Trash** page
restores it as a draft, or removes it for good with **Purge**. A singleton has no trash: **Delete** removes it.

Every save keeps a revision with who made it: the sign-in name, or "API token" for the static token. Versions saved before
this was recorded show no name. The record's **Revisions** page lists them with the fields that differ from the current draft, and **Restore** makes an earlier revision the draft again (see [ADR 0011](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0011-revision-history.md)).

## What you see depends on your role

The panel shows only the types and records your role allows. A field can be hidden or read-only for a role. See [accounts and roles](../accounts/).

## Other pages

- **Forms**: the inbox of each declared form (see [forms](../../developer-guide/forms/)).
- **Dashboard**: counts per type, a list of types with drafts, and the ten latest changes you may see, with who made them.
  A record not saved since this was added is not listed, and deleted records are not shown.
- **Schema**: the content model, read-only.
- **Command palette**: type to jump to a type or record.

**Finding by title.** The box above a list, every picker and the command palette find a record by any part of its title,
ignoring letter case and accents. The browser fetches the titles you may see and searches them itself. It reads up to 5000
records of a type and says so when there are more. Text inside records is not searched.
