---
title: "Localisation architecture"
description: "How translations are stored, published and merged on read."
weight: 35
---

Built for `fields` mode (ADR 0032, 0033, 0056). `document` mode is declared and can be read, but nothing writes
it yet. To configure and use translations, see the [user guide](../../user-guide/localisation/).

## Storage

A record holds the default-language value of every field, so it is complete without any translation. Each other
language has one overlay with the localised fields only:

```json
{ "title": "Dzień dobry" }
```

The overlays are kept with the record, not as records of their own.

## Draft, live and revisions

Translations follow the record. Writing one changes the draft; publishing the record copies every language to
the live value at once, and public reads use only that. A revision holds the record and all its translations,
so restoring or discarding covers every language.

## Reading a language

The resolver takes the requested language and its fallback list, and applies the **first** overlay it finds on
top of the record. A structure such as a rich text document is replaced as a whole.

It does not fill a missing field from the next language in the chain: a field absent from the overlay shows the
default-language value. If the chain reaches the default language first, the record is served as it is. If the
chain ends without either, the record is not available: a single read answers `404`.

The editorial chain (`fallback`) serves signed-in reads and previews; the public chain (`public_fallback`)
serves everyone else and the S3 snapshot.

## Limits

- A list read with `?locale=` leaves out records that are unavailable in that language, so a page can hold
  fewer items than its limit.
- Slugs are unique in the default language only and cannot be translated.
- Term paths in taxonomy pickers and in the option API are in the default language.
- The public API has no full-text search (panel title search matches titles in the browser).
