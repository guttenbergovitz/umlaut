# Roadmap: what to build next

For agents and people picking up work. Tasks and their state live in beads (`bd ready`); this page gives the
order and the reason. The public progress pages are generated from [parity.md](parity.md).

## Goal

A marketing administrator or editor does their daily work without a developer: builds a landing page,
changes it, gets it checked and publishes it.

As of v0.35.0 (2026-12-27) an editor can build a landing page: sections with pictures, ordered lists of chosen
records and quotes, added, folded, moved and published from the panel.

## Stage 1: page building (done in v0.35.0)

Delivered: real names and written order inside sections, pictures, files and chosen records in them (ADR 0060),
adding, folding, duplicating and ordering sections, ordered lists of records, and errors at the field. A
walk-through as an editor account built and published such a page.

Left in epic `umlaut-4hp`, now:

1. `umlaut-4hp.5`: single groups, tabs and sections. Needs an accepted ADR and a contract change.
2. `umlaut-4hp.7`: `hidden: true` on fields inside sections.

## Stage 2: editorial process

Starts when epic `umlaut-4hp` is closed; beads blocks its tasks until then.

1. Approval before publication (`umlaut-tdt.19`).
2. Scheduled publication (`umlaut-tdt.18`), after approval.
3. Navigation menus (`umlaut-1ro.11`).
4. Recent changes on the dashboard (`umlaut-tdt.37`).

Approval and scheduling need their own ADR (ADR 0053).

## Stage 3: AWS

Deploy the written templates to a real account and measure (`umlaut-a6m`, `umlaut-34n`). It needs the
owner's account, and nothing that costs money is started without asking. `task demo:up` covers trying the
product locally in the meantime.

## Not scheduled

Webhooks (`umlaut-8xo.4`) wait for a concrete receiver. The AI assistant and the MCP server are not planned
yet. Search and free sorting of lists stay out (ADR 0052).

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
