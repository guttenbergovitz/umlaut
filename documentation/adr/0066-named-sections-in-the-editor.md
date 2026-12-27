# 0066 Named sections in the editor

- Status: Accepted
- Date: 2026-12-27

## Context

ADR 0061 gave the editor tabs and left named and collapsible sections until a model needs them. The owner has asked
for them.

## Options considered

1. Keep tabs only.
2. A `section` name on a top-level field; neighbouring fields with one name share a box.
3. A section tree declared apart from the fields, with folding options.

## Decision

Option 2. `section: Venue` on a field of the main column. Fields written one after another with the same name, in the
same tab, share a box named after it. A box starts open and can be folded. It changes only the panel. It is refused on
a sidebar field and on a sub-field of a group or block.

## Consequences

- Existing models load unchanged.
- The same name written in two places gives two boxes; order stays the order of the fields.
