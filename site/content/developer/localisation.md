---
title: "Localisation architecture"
description: "How translations are stored as overlays and merged on read. Decided, not yet built."
weight: 35
---

> **Status: decided, not built** (ADR 0032, 0033). This page records the design the code will follow.

## Overlays

The base record holds the default-language value of every field, so a record is complete without any translation.
Each translated language has one overlay document per record, containing only the localised fields at their own
paths:

```json
{ "title": "Dzień dobry", "body": [ ] }
```

A read for a language merges the overlay onto the base, field by field. A localised structure, such as a list of
blocks or a rich text document, is replaced as a whole, not merged entry by entry.

## Fallback

The reader's language is resolved through its fallback chain, then the default language. Editing uses the same
resolution as the baseline: an untranslated field shows the inherited value and follows later changes to it until
the editor saves a translation.

## Revisions and drafts

A revision stores a complete snapshot: the base and every overlay. Restoring writes them back together, so a draft
and its history apply to every language at once.

## Search

The search index is derived from the merged record. There is one index entry per record and language, so a search
in one language does not match text from another (ADR 0036).

## Storage

Overlays live in their own table keyed by record and language. Storage backends implement the same merge contract
(ADR 0008).
