---
title: "Localisation"
description: "How records are translated and how a reader gets the right language. API built, editor not yet."
weight: 45
aliases:
  - "/guide/localisation/"
---

One site in several languages. Each record holds its translations, and a reader gets the closest language they can read.

**Use this when** you publish the same content in more than one language.
**Partly built.** Developers can write translations through the API; the admin panel cannot yet.

> **Status.** Field-by-field translation works: `?locale=` on reads, and `GET` and `PUT` on
> `/api/v1/{type}/{id}/translations/{locale}`. Publishing the record makes its translations public
> (ADR 0056). Not built: editing in the panel, whole-document translation, and translated slugs.

## Configure the locales

The content model declares the languages the site uses, and their fallbacks. A locale not listed is refused.

```yaml
locales:
  default: en
  supported: [en, pl, de, pt, pt-BR]
  fallbacks:
    pt-BR: [pt, en]
```

## Choose how a type is translated

Each type picks a policy:

| Policy | What is translated |
| --- | --- |
| `shared` | nothing: one value for all languages (the default) |
| `fields` | the fields marked `localized: true`; the rest are shared |
| `document` | the whole record: each language has its own complete edition |

```yaml
collections:
  pages:
    localisation:
      mode: document
      fallback: chain
      public_fallback: none
```

`fallback` applies in the editor: a missing translation shows the value of the next language in the chain.
`public_fallback` applies to readers. The default `none` returns no value rather than another language's
text, so a reader never sees the wrong language by accident.

## Relations, media and system fields

These are shared across languages. A relation points at the same record in every language, and a media item is
the same file; only its alt text and caption can be translated, as part of a rich text document.

Next: [localisation architecture](../../developer/localisation/) for how translations are stored.
