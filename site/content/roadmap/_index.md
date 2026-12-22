---
title: "Roadmap"
description: "Where umlaut stands, what comes next, and how each area is progressing. No dates: order and status only."
weight: 25
---

The roadmap is the list of features needed for the full product scope (ADR 0009), grouped in
areas. Each area's status is generated from that list, so the pages below always match what is
built. The [status table](status/) gives the totals.

A feature has one of three states:

- **Done**: it works, with tests.
- **Decided**: its decision is accepted in an ADR, but nothing is built yet.
- **Open**: neither built nor decided.

## Stages

Stages give the order of work. A stage starts once the one before it is usable. Work inside a stage can
run in parallel.

1. **Foundations.** Content model, validation, storage, the admin panel, users, roles and sessions. Most
   of this is done; the open items are repeatable collections and typed blocks (ADR 0042, 0043, decided).
2. **Editorial and media.** Media library and its delivery, the editorial workflow: scheduling (ADR 0046),
   approval and revisions. Media is well along; the workflow is at the start.
3. **Delivery.** Stable public reads: GraphQL alongside REST (ADR 0034), lookup by slug (ADR 0038),
   list paging (ADR 0041), public queries, webhooks (ADR 0035). Next in line after stage 2.
4. **Rich content and localisation.** Rich text (ADR 0030), images, tables and embeds (ADR 0031), and
   localisation (ADR 0032, 0033). Decided, not built. These change the record format, so they come after
   the delivery contract is stable.
5. **Integrations and operations.** Storage backends beyond SQLite (ADR 0008), sign-in with an identity
   provider (ADR 0047), second factor (ADR 0048), backup, deployment, export for static sites and language
   models (ADR 0037).
6. **Quality.** Runs alongside every stage: the contract tests, the browser tests, the lint and architecture
   rules, and the performance targets.

## What is not planned

The product scope excludes a built-in site theme and public template rendering. Consumers render their
own pages; the API and the admin panel are the only interfaces umlaut serves (see ADR 0034).
