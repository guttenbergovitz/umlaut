---
title: "Localisation"
description: "Translate records, and choose what a reader gets when a translation is missing."
weight: 45
aliases:
  - "/guide/localisation/"
---

One site in several languages. Each record holds its translations, and a reader gets the closest language they can read.

**Use this when** you publish the same content in more than one language.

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
      mode: fields
      public_fallback: none
    fields:
      title: {type: text, localized: true}
```

`public_fallback` is what readers get when a record has no translation at all in the language they ask for:

| `public_fallback` | A record not translated into German |
| --- | --- |
| `none` (default) | is not found |
| `default` | is served in the default language |
| `chain` | is served in the first fallback language that has it |

`fallback` is the same choice for signed-in reads and previews, and defaults to `chain`.

A record that has **some** German text is served as German, and every field left empty shows the
default-language value.

`document` mode is not editable yet: such a type can be declared and read, but the panel offers no translation.

## Translate a record

1. Open the record and choose **Translate: pl** (or another language).
2. Fill in the fields. The original is shown above each one. Leave a field empty to keep the original.
3. Save. The translation is now part of the draft.
4. Choose **Publish changes** on the record. All languages become public together.

Clearing every field and saving removes the translation.

The form offers localised text, textarea, rich text, number, integer, email, URL, date and datetime fields.
Yes/no, select, relation, media, structured and slug fields have no translation input.

## Read a language from your site

```
GET /api/v1/pages/{id}?locale=pl
```

The `Content-Language` header of a single read names the language served. A list with `?locale=` leaves out
records that are not available in it, so a page may hold fewer items than asked for.

Programs write translations with `GET` and `PUT` on `/api/v1/{type}/{id}/translations/{locale}`.

## Relations, media and system fields

These are shared across languages. A relation points at the same record in every language, and a media item is
the same file. The alt text and caption of an image inside rich text are translated with that document.

Next: [localisation architecture](../../developer/localisation/) for how translations are stored.
