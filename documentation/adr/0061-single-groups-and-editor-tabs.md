# 0061 Single groups and editor tabs

- Status: Accepted
- Date: 2026-12-27

## Context

A group must be repeatable, so one set of fields, such as a teaser for sharing, cannot be declared. The
record editor has one main column, so a long model is one long form; `placement: sidebar` moves a field beside
it and `seo: true` folds the search engine fields away. The reference also has single groups, tabs, named
sections and collapsible parts.

The storage and check code already handles a group that holds one object; only the model loader refuses it.

## Options considered

1. Do nothing. Fields are prefixed (`seo_title`, `seo_description`) and the form stays long.
2. Allow single groups only. Fields that belong together get one box, but the form stays long.
3. Single groups and a `tab` name on top-level fields.
4. All of the reference: also named sections inside tabs and collapsible sections.

## Decision

Option 3. Named and collapsible sections wait until a model needs them.

**Single group.** `repeatable` may be left out of a `group`. The value is one object, not a list. `blocks`
stay repeatable.

- The panel does not store a group whose sub-fields are all empty or unchecked. The API stores what it is sent.
- `required: true` on the group means the object must be there. A required sub-field applies only when it is.
- The editor shows the fields in one box, without add, remove or move.
- Nesting stays one level, and references inside follow ADR 0060.

**Tabs.** A top-level field may name a tab: `tab: SEO`. Tabs appear in the order they are first named.
Fields without one are in a first tab, "Content". A model that names no tab looks as it does now.

- A tab changes only the panel. It does not change stored data, the API or permissions, and the model gate
  ignores it.
- A tab holding an error or a required empty field says so, and after a refused save the first such tab is
  open.
- Without the panel script every tab's fields are shown one after another.
- `tab` is refused on a sub-field of a group or block, and on a field with `placement: sidebar`.
- The side drawer shows the fields without tabs.

## Consequences

- Existing models load unchanged: a group without `repeatable` is refused today, so none has one.
- Turning a repeatable group into a single one, or back, changes the stored shape. The model gate already
  reports it as breaking.
- A generated client must treat a single group as an optional object.
- The model contract gains two things: an optional `repeatable` for groups, and `tab`.
