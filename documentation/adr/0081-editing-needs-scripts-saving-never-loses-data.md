# ADR 0081: Editing some fields needs JavaScript, saving never loses them

- **Status:** Proposed
- **Date:** 2026-12-29

## Context

ADR 0017 says: "Pages work without JavaScript. Drawer, command palette and inline pickers are progressive
enhancements in small vanilla scripts." The last open criterion of `umlaut-tdt.21` asks for the same.

The record form was checked in a browser with JavaScript off on 2026-12-29:

| Part | Without JavaScript |
| --- | --- |
| Overview, lists, media, roles, content model, record pages | open |
| Plain fields: text, numbers, dates, choices | can be edited |
| Sections of a page: add and move | work, each with a page load |
| Saving a record | works; relations, formatted text and sections keep their values |
| Relation | shows no name of the chosen record, and the choice cannot be changed |
| Formatted text | shows no text and cannot be edited |

So the rule has not been true since the picker (ADR 0025, ADR 0042) and the text editor were built, and nothing tells
the editor why a field is empty.

## Options considered

### Option A: say what is true and protect the data

- Benefits: the rule matches the panel, and a test keeps the part that matters: a save without scripts loses nothing.
- Costs and risks: someone without JavaScript cannot choose a record or edit formatted text.

### Option B: build a fallback for both fields

- Benefits: ADR 0017 stays as it is.
- Costs and risks: a relation needs a plain list of records in every form, read from storage each time the form opens,
  which on DynamoDB costs reads for every editor (ADR 0052). A page with ten blocks needs ten such lists. Formatted
  text needs a second way to write it. Both must be kept working for a case that no one has asked for.

## Decision

Option A. This replaces the sentence of ADR 0017 quoted above with these rules:

- Every page of the panel opens without JavaScript, and forms are sent as plain HTML forms.
- Choosing a record or a file, and editing formatted text or a table, need JavaScript.
- A save without JavaScript keeps the value of every field that could not be edited.
- The record form says so in one line when JavaScript is off.
- A new field or control works without JavaScript when plain HTML can do it at no extra cost. When it cannot, it follows
  the two rules above.

Work after acceptance:

- One `<noscript>` line on the record form.
- One browser test with JavaScript off: it saves a record with a relation, formatted text and sections, and checks that
  only the changed field is different.
- A note in ADR 0017 that points here.

## Consequences

- `umlaut-tdt.21` closes when the line and the test exist.
- Accessibility is a separate matter: keyboard and screen reader support stay required, with JavaScript on.
- If a real user needs to edit without scripts, option B can still be added for one field at a time.

## Not included

- A way to choose records or edit formatted text without JavaScript.
- The public site, which umlaut does not render.
