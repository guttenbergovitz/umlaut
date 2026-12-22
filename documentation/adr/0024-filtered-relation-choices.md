# 0024 Filtered relation choices

- Status: Accepted
- Date: 2026-12-22

## Context

Editors often need to pick from part of a collection, for example only active authors or only
published reviewers. A relation (ADR 0015) lets any record of the target type be chosen, so an
editor sees records that are not valid for that field. The rule has to live in the content model,
so the picker and the write check apply the same condition.

## Options considered

### Option A: A second, record-backed select type

- Benefits: its own presentation and its own options.
- Costs and risks: duplicates record lookup, validation and deletion protection, which relations
  already have.

### Option B: An optional filter on the relation field

- Benefits: one declaration on the field. The picker and the write check read the same condition,
  and reference deletion protection (ADR 0015) still applies.
- Costs and risks: the filter must be checked against the target's fields when the model loads.

## Decision

**Option B.** A relation field may declare `filter`, a map of equality conditions on fields of its
target collection:

```yaml
author:
  type: relation
  to: authors
  filter:
    active: true
```

1. **Conditions.** Each key is a field of the target. Conditions combine with AND. Each value is
   compared with the stored value by equality. Text, textarea, slug, date, datetime and select
   take strings, numbers take numbers, booleans take booleans. Groups, blocks, repeatable fields
   and relations cannot be filtered.
2. **Load-time checks.** The model is refused when `filter` is used on a non-relation field, names
   an unknown or unfilterable target field, or gives a value of the wrong type. A select value must
   be one of the target's options.
3. **Writes.** Every chosen record of a filtered relation must match the filter at save. A record
   that does not match is refused with a field error that names the filter. Saves that keep an
   existing choice are refused too, so the editor replaces it.
4. **Pickers.** The picker offers only matching records. A stored choice that no longer matches
   stays selected and visible, so editing does not silently drop it (ADR 0062 treats existing data
   the same way).
5. **Options endpoint.** `GET /api/v1/{type}/options` accepts `filter[field]=value` with the same
   parsing as list filters. The caller chooses the filter; the model's relation filter is applied
   by the admin picker and by write checks, not by this endpoint.

## Consequences

- Published snapshots keep their IDs even when the target stops matching. The next save of the
  owning record must replace the choice.
- A filter on a hidden target field also decides which records appear in the picker. The picker
  therefore applies the filter to the stored record, not to what the viewer can see, and the
  label still hides hidden fields. Declaring a hidden field as a filter is a model decision and is
  noted in the reference.
- Filters are equality only. Ranges, patterns and relation-based filters need their own decision.
