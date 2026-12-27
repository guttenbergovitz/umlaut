# Roadmap: what to build next

For agents and people picking up work. Tasks and their state live in beads (`bd ready`); this page gives the
order and the reason. The public progress pages are generated from [parity.md](parity.md).

## Goal

A marketing administrator or editor does their daily work without a developer: builds a landing page,
changes it, gets it checked and publishes it.

As of 2026-12-27 the panel serves articles and blogs well. It does not yet serve page building: a section
cannot hold a picture or a reference, and editing several sections is slow.

## Stage 1: page building (epic `umlaut-4hp`, now)

Take the items in order. Each depends on the one before.

| # | Task | What it gives the editor |
| --- | --- | --- |
| 1 | `umlaut-4hp.1` | real names and the written order inside sections |
| 2 | `umlaut-4hp.2` (with `umlaut-3ps`) | pictures, files and chosen records inside sections; needs an accepted ADR |
| 3 | `umlaut-4hp.3` | add, collapse, duplicate and reorder sections |
| 4 | `umlaut-4hp.4` | errors and required marks at the field |
| 5 | `umlaut-4hp.5` | single groups, tabs and sections |
| 6 | `umlaut-4hp.6` | a usable phone layout |

The stage is done when items 1 to 4 let an editor build a page with a hero picture, a list of chosen
records and a quote, and a walk-through in a browser confirms it.

## Stage 2: editorial process

Starts when stage 1 is closed.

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
   with a model that has sections. Tests alone missed every item of stage 1.
5. Report what was checked and what was not. Commit, release and push only after the owner agrees.
