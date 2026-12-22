# 0038 Slug uniqueness and lookup

- Status: Accepted
- Date: 2026-12-22

## Context

Pages are addressed by a readable slug as well as by ID. Two records with the same slug make a
public address ambiguous, and a slug that changes silently breaks links. The public API needs a
lookup by slug that never returns a draft.

## Options considered

1. Slug unique only by convention. Clashes appear in production.
2. Uniqueness checked in the application only. Two concurrent writes can still clash (ADR 0039 adds
   the storage backstop).
3. Uniqueness per type, field and locale, checked on drafts and published records of all records, with
   a lookup that reads published records only.

## Decision

Option 3.

- Every non-empty value of a `slug` field is unique per record type, field and locale. A clash is a
  field validation error on the slug field, and the API answers with a problem response (ADR 0023).
- The lookup slug of a type is the field named `slug`, or else the first `slug` field declared.
- Public lookup reads published records only: `GET /api/v1/{type}/by-slug/{slug}`, with an optional
  `locale` query parameter. A draft never resolves publicly.
- When a published record changes its slug, the old slug keeps resolving until the record is published
  again. After that the old slug is not found.
- The ID routes do not change. A record is always reachable by its ID.
- The lookup route is checked against the ID routes by the route test (ADR 0021), so the two cannot shadow
  each other.

## Consequences

- Pages can be linked by slug and by ID, and slug changes do not break links at once.
- Translations may share a slug across locales.
- Lookup needs the published snapshot to carry the slug, so publication stores it.
