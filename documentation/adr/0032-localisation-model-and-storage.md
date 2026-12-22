# 0032 Localisation model and storage

- Status: Accepted
- Date: 2026-12-22

## Context

Sites publish in several languages. Translations must not duplicate a whole record for every locale,
because edits would drift apart, and the default language must stay complete for every reader.

## Options considered

1. One record per locale. Simple to query, but each edit has to be made in each record.
2. Translation columns next to the base value, one per locale. Works for scalars, awkward for structures
   such as lists and rich text.
3. Overlays: the base record holds the default-locale value, and translations are stored separately, at
   the same field paths, merged on read.

## Decision

Option 3.

- A field declares `localized: true`; the default is `false`.
- The base record holds the default-locale value. Translations are stored as one overlay document per
  record and locale, containing only the localised fields at their original paths.
- Reads merge the overlay onto the base for the requested locale. Structural fields, such as a list of
  blocks or a rich text document, are localised as a whole value.
- Locales and fallback chains are configuration. For example, `pt-BR` falls back to `pt`, then to `en`.
- Relations, media references and system fields are shared across locales.
- Revisions store a complete snapshot: the base and all overlays. Restore writes both back, so history and
  drafts apply to every locale together.
- Full-text indexes are derived; the indexer merges the overlay before indexing, one entry per record and
  locale.

## Consequences

- Editing the default language never touches translations, and a translation records only what it changed.
- Reads need the merge step. Lists must page on the merged result (ADR 0021).
- Storage gets one more table or document kind, which the storage backends must implement (ADR 0008).
- Editorial fallback and public fallback can differ; ADR 0033 sets the policy per type.
