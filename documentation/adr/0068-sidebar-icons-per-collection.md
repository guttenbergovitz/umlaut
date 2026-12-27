# 0068 Sidebar icons per collection

- Status: Accepted
- Date: 2026-12-27

## Context

Every sidebar entry had the same page icon, and collections and singletons shared one list.

## Options considered

1. Choose icons by the kind of type only: media, vocabulary, singleton, other.
2. The same, and let the model name one with `icon:` on a collection, from the panel's own set.
3. Let the model ship SVG.

## Decision

Option 2. An unknown name falls back to the icon of the kind, so a model stays loadable. It changes only the panel.
Shipping SVG from a model is refused: it is markup from a file, in every page.

## Consequences

- The model contract gains an optional `icon`.
- The set is the one vendored with the panel; a new symbol needs a panel release.
