# 0060 Images, files and relations inside blocks and groups

- Status: Accepted
- Date: 2026-12-27

## Context

A group or a block holds plain values only: `image`, `file` and `relation` are refused when the model loads.
So a page section cannot have a picture or a list of chosen records, and the panel cannot be used to build a
landing page. Reference checks, where-used and delete protection look at top-level fields, and images in
rich text are not checked on write at all.

## Options considered

1. Keep sections plain; the editor types an ID or a URL. No checks, broken links after a delete.
2. Make each section kind its own collection and have the page list them by relation. Works today, but an
   editor builds one page across several screens.
3. Allow the three reference types inside groups and blocks, with the same rules as at top level.

## Decision

Option 3.

**Model.** A group or block field may be `image`, `file` or `relation`, with `to`, `filter` and `multiple` as
at top level. Nesting stays one level: no group or blocks inside them, and no `slug`, `repeatable`,
`max_items` or `from`.

**Data.** A value is an ID, or a list of IDs with `multiple`, inside the section's object. Stored records and
existing models do not change.

**One walk.** A single function lists every reference of a record's data: top-level fields, group entries,
block entries and image nodes in rich text. Validation, where-used, delete protection, publishing media with
a record and the panel's pickers all use it.

**Writes** (create, update, translation, revision restore) require each reference to name a record that
exists and is not in the trash, of an image type for `image` and for rich text images, and meeting `filter`.
The error is reported on the top-level field and names the item and the sub-field.

**Delete** is refused while the record is used anywhere: draft, public copy or translation.

**Publishing** works as at top level. The public copy carries the IDs and does not publish the targets; the
panel offers to publish unpublished media together with the record. A related record that is not published
is not readable through the public API.

**Access.** If the viewer may not read the target type of any reference inside a group or blocks field, the
whole field is read-only for them. A single locked sub-field would have to travel through the form as hidden
input, which the client can change.

**Translations.** The panel's translation form still does not edit groups or blocks. Translations written
through the API are checked like any other write.

## Consequences

- An editor can build a page with pictures and chosen records.
- A role that edits pages also needs to read `media` and the related types, or the sections are read-only.
- Stored rich text that names a missing or non-image media record is refused at its next save. It keeps
  being served until then.
- Each save reads every referenced record once. Sections are bounded by `max_items`; no index is added.
- Where-used names the top-level field, not the section.
