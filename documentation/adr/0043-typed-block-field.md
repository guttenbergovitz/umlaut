# 0043 Typed block field

- Status: Accepted
- Date: 2026-12-22

## Context

Pages mix kinds of content: a paragraph, a quotation, an image. A collection of one fixed shape cannot
express that. Editors need an ordered list in which each entry has a type and its own fields.

## Options considered

1. One collection with every possible field, most empty. Unclear to editors and noisy in the API.
2. One collection per block kind, arranged by the page. Splits the editorial order across fields.
3. A block field: an ordered list of entries, each one of a declared variant with its own fields.

## Decision

Option 3. A `block` field declares variants under `blocks`, each with its own `fields`. The order of
the declarations is the order the editor offers them. A variant key is non-empty and stays stable once
records use it, because stored entries refer to it.

```yaml
body:
  type: block
  limit: 20
  blocks:
    text:
      fields:
        content:
          type: textarea
          required: true
    quote:
      fields:
        content:
          type: textarea
          required: true
        attribution:
          type: text
```

- `limit` is optional and follows the collection rules (ADR 0042).
- An entry holds its variant key and its values. Validation names indexed paths, as collections do.
- A variant may be renamed in its label, not its key.

## Consequences

- Rich text (ADR 0030) and tables (ADR 0031) can be variants later without changing the block contract.
- Removing a variant that records use is a breaking schema change, caught by the change gate (ADR 0010).
