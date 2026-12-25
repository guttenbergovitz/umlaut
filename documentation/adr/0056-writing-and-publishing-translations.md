# 0056 Writing and publishing translations

- Status: Accepted
- Date: 2026-12-25

## Context

ADR 0032 and ADR 0033 are accepted, and records store translations and serve them with `?locale=`.
Nothing writes them. Two parts of those decisions are also missing: publishing copies only the base
data to the live value (ADR 0050), so a public read would show a translation the moment it is saved;
and revisions do not hold translations, so restore and discard would not cover them.

## Options considered

1. **Add the write path only.** Smallest, but publishes drafts.
2. **Translations get the draft, live and revision rules of the record.** One publish for all locales.
3. **A publication state per locale.** Needed by `document` mode later; more state and more UI now.

## Decision

Option 2, for `fields` mode first:

1. Publishing copies translations to a live value; public reads use only that. Revisions hold the base
   and all translations, and restore and discard write both.
2. The API gains `GET` and `PUT /api/v1/{type}/{id}/translations/{locale}` for the localised fields,
   with the update right and `If-Match`. The contract lands first (ADR 0002).
3. The editor gains a locale switcher that shows the base value beside each localised field.
4. `document` mode and per-locale publication need a later ADR. Until then a type that declares
   `document` can be read but not edited per locale.

## Consequences

- A storage change in every backend, covered by the shared contract tests.
- Publishing a record publishes all its locales together.
- Localised slugs need their claims per locale (ADR 0039).
