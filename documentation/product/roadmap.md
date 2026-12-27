# Roadmap: what to build next

For agents and people picking up work. Tasks and their state live in beads (`bd ready`); this page gives the
order and the reason. The public progress pages are generated from [parity.md](parity.md).

## Goal

A marketing administrator or editor does their daily work without a developer. The measure: an editor finds
content, changes it without risk to anyone's work, and publishes it together with others.

## Stage 1: page building (done in v0.35.0)

Delivered: real names and written order inside sections, pictures, files and chosen records in them (ADR 0060),
adding, folding, duplicating and ordering sections, ordered lists of records, and errors at the field. A
walk-through as an editor account built and published such a page.

The rest of epic `umlaut-4hp` followed: hidden fields inside sections, and single groups with editor tabs
(ADR 0061). Named and collapsible sections wait until a model needs them.

## Stage 2: editor experience (now, epic `umlaut-qah`)

Take the items in order.

| # | Task | What it gives the editor |
| --- | --- | --- |
| 1 | `umlaut-0va` | a save no longer replaces someone else's work without a word |
| 2 | `umlaut-qah.1`, then `qah.2`, `qah.3` | tables and embeds (ADR 0031, brought back by ADR 0062) |
| 3 | `umlaut-qah.11` | finding a record by its title; needs an accepted ADR, as ADR 0052 leaves search out |
| 4 | `umlaut-clm`, `umlaut-tdt.37` | who changed what, and recent changes on the dashboard |
| 5 | `umlaut-qah.4`, `qah.5`, `qah.6` | default values, number limits, option labels, file rules |
| 6 | `umlaut-qah.7` to `qah.10` | date rules, read-only fields, named sections, further field types |

The field and option gaps come from a comparison of the two content models on 2026-12-27. The reference is read
only; its schema shows what it declares, not how well its panel handles it.

## Stage 3: editorial process

After items 1 to 4 of stage 2.

1. Approval before publication (`umlaut-tdt.19`).
2. Scheduled publication (`umlaut-tdt.18`), after approval.
3. Navigation menus (`umlaut-1ro.11`).

Approval and scheduling need their own ADR (ADR 0053).

## Stage 4: AWS

Deploy the written templates to a real account and measure (`umlaut-a6m`, `umlaut-34n`). It needs the
owner's account, and nothing that costs money is started without asking. `task demo:up` covers trying the
product locally in the meantime.

## Not scheduled

Webhooks (`umlaut-8xo.4`) wait for a concrete receiver. The AI assistant and the MCP server are not planned
yet. Free sorting and filtering of lists stay out (ADR 0052).

## How to work on an item

1. `bd ready`, then `bd update <id> --claim`. One item at a time, on its own branch from `develop`.
2. A structural change starts with a Proposed ADR that the owner accepts. A contract change goes into
   `contracts/` in its own commit, before the code.
3. Write the failing test first. `task check` must pass.
4. For anything an editor sees: walk through it in a browser as that editor, on a wide screen and at 390 px,
   with a model that has sections. Do it as an editor account, and on a published record as well as a new one.
   Tests alone missed every item of stage 1. On a phone, look at the screen itself: a full-page screenshot
   draws fixed bars in the middle of the page.
5. Report what was checked and what was not. Commit, release and push only after the owner agrees.
