# 0042 Repeatable collection field

- Status: Accepted
- Date: 2026-12-22

## Context

Editors need repeatable groups of fields, such as a list of links, each with a label and a URL, or a
list of sections in a page. The schema has a single `group` for a fixed set of fields, and no way to
repeat it.

## Options considered

1. Repeat the fields by numbering them (`link1_label`, `link2_label`). Breaks the schema on every change.
2. A list of objects validated against a declared set of fields, stored as one JSON value.
3. A separate table per repeatable field. Precise, but heavy for editorial lists.

## Decision

Option 2. A `collection` field holds an array of objects. Each object is validated against the declared
fields, and array order is editorial order. It is kept in every read.

- `limit` is optional. Without it, at most 100 entries are accepted; a configured limit must be from 1
  to 100.
- A collection cannot contain another collection. Nesting of structured fields stops at depth four.
- Validation errors name indexed paths, such as `sections[1].heading`.
- Entries may reference records, and reference targets are checked by the content service (ADR 0015).
- The editor adds, removes and moves entries.

## Consequences

- No storage migration: records already store JSON values.
- Configuration, validation and the editor enforce the same limit and nesting rules, so each is tested.
- Richer entry types arrive as their own decisions.
