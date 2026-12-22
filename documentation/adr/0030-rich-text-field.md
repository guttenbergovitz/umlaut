# 0030 Rich text field

- Status: Accepted
- Date: 2026-12-22

## Context

Editors need formatted text: headings, lists, quotations and links. Storing HTML makes validation and
safe rendering hard. Storing Markdown makes the editor and the other content types inconsistent. Rich
text also has to support images, tables and embeds later (ADR 0031) and localisation (ADR 0032).

## Options considered

1. Raw HTML in a text field. Simple, but every consumer must sanitise it, and nothing can be validated.
2. Markdown as the canonical format. Readable, but the rules for images, tables and embeds have to be
   bolted on, and two formats would exist (Markdown and the editor's own).
3. A structured document tree, validated on write, with the HTML generated from that tree on read.

## Decision

Option 3. A `richtext` field stores a document tree in the ProseMirror JSON shape: block nodes, marks
and attributes.

- Allowed blocks: paragraphs, headings from level 2 to 4, bullet and ordered lists, blockquotes and line
  breaks.
- Allowed marks: bold, italic and link.
- Links accept absolute `http` and `https` addresses, root-relative paths and fragment references.
- A write with an unsupported node, mark, attribute or link destination is refused, and the error names
  its field path.
- The renderer generates HTML from the validated tree. It escapes every text value.
- Raw Markdown is not a rich text format. A `textarea` field holds Markdown text for consumers that want
  it. A future Markdown paste or import parses into the document tree on write.

## Consequences

- One canonical format, one validator and one renderer. Consumers never receive unvalidated HTML.
- A document is one value, so it can be localised as a whole (ADR 0032).
- New node kinds follow their own contracts (ADR 0031). Each one needs a validator change and tests
  before the editor offers it.
- The editor is a separate increment. Until it lands, rich text is stored and rendered, and editors use
  the JSON form only through the API.
