# 0025 Inline editing of related records

- Status: Accepted
- Date: 2026-12-22

## Context

A relation field (ADR 0015) lets an editor choose a record that exists. Two gaps remain:

- Creating a related record from the form already works. The new record's fields sit inside the host
  form (`<field>__new.<sub>`) and the record is saved on the host's save. This keeps unsaved host
  edits (ADR 0024 keeps the picker's choice rules).
- Editing an existing related record has no path. An editor must leave the host, open the target and
  come back to search for the record again.

Nesting a second record's fields inside the host form has costs: the two records have separate
revisions and publication lifecycles, and validation errors from both share one form.

## Options considered

### Option A: Keep in-form creation and add an in-form edit

- Benefits: no new mechanism, existing tests stay valid.
- Costs and risks: edits of two records share one save and one error list. Each nesting level adds
  more form fields and more ways for a save to fail for the wrong record.

### Option B: Drawer backed by server-rendered record form fragments

- Benefits: each record keeps its own save, revision and publication lifecycle. Validation errors
  stay with the record they belong to. Host edits stay in the host form while the drawer is open. The
  field renderers and application services are reused.
- Costs and risks: fragment endpoints, a JSON completion response on save, CSRF on each fragment save,
  and nesting limited to one level so drawers cannot stack without bound.

## Decision

Accepted: Option B. A reference picker offers "Create new" and "Edit" for a selected record when the
viewer may create or change the target type. The action loads the target's editor form into a drawer.
A successful save closes the drawer and updates the picker's label, without touching the host form's
unsaved values. In-form creation (Option A, as it is today) is retired once the drawer ships, and its
tests move with it.

Rollout, in this order:

1. Edit an existing related record in the drawer. Nothing exists for this today.
2. Move creation into the drawer. The in-form creation stays until the drawer passes the same tests,
   then its code and tests are removed.

The drawer must show what a save did to the host: after a related save the message reads that the
related record is saved and the host is not. Closing a drawer with unsaved changes asks first. The
drawer traps focus, closes on Escape and returns focus to the picker.

## Consequences

- Each saved related record keeps its own revision history.
- Drawer saves need CSRF on the fragment endpoint and the same permission checks as the full editor.
- Nesting stops at one level: a related record opened from the drawer cannot open another drawer.

## Implementation status

Done:

- Edit and create of a single relation's record in the drawer, with the vendored reference picker
  (`internal/ui/assets/admin.js`). Routes: `GET|POST /admin/records/{id}/drawer/edit`,
  `GET|POST /admin/{type}/drawer/new`, `GET /admin/{type}/options` (plain array, filter as JSON).
- In-form creation for single choices is removed. Multiple choices keep their list and in-form
  creation until their own decision.
- Each kit file is its own asset route. This keeps `/admin/{type}/options` free of conflicts.

Not done, because the vendored script is shared with the reference product and is not edited here:

- The drawer closes without asking when a form has unsaved changes. The decision above requires the
  question, so this is an open gap that the reference product must close first.
- A single choice needs the script. Without it the picker has no search, so the chosen record can be
  seen but not changed.

