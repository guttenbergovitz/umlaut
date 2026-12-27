# 0062 Tables and embeds are back in scope

- Status: Accepted
- Date: 2026-12-27

## Context

ADR 0031 decided how tables and embeds work in rich text and as a `table` field. Only images were built
from it. ADR 0053 then left complex tables and video embeds out until a concrete need. The owner has now
stated that need: editors must be able to put tables and embeds in their text.

## Options considered

1. Keep them out. Editors paste a picture of a table and a bare link.
2. Write a new, smaller design. It would restate ADR 0031 and leave two decisions to read.
3. Lift the exclusion and build ADR 0031 in slices.

## Decision

Option 3. ADR 0031 stands unchanged; this record lifts ADR 0053's exclusion for tables and embeds only.

The slices, each with its validator and tests before the editor offers it:

1. Tables in rich text, without merged cells.
2. The `table` field with its options.
3. Video embeds from YouTube and Vimeo.
4. Map embeds.

Dailymotion, Bluesky and X wait until someone asks. Location, the video field and JSON fields stay out.

## Consequences

- The editor gains one dependency, `@tiptap/extension-table`, at the version of the other Tiptap packages.
- Video embeds add outbound requests from the server, with the limits ADR 0031 sets. A deployment without
  outbound access keeps the link and reports the error.
- A client that renders the JSON tree itself must learn the new node types. One that takes the rendered
  HTML needs nothing but styles and the small player script.
- The page's own content security policy must allow the providers it embeds.
