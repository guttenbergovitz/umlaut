---
title: "Roadmap"
description: "The stages of the work, what each one delivers, and what is built today. No dates: order and status only."
weight: 25
---

The roadmap follows the AWS-first direction (ADR 0051), not full parity with the reference CMS. It is ordered in stages, and each area's status is
generated from the [parity list](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/parity.md),
so the pages below match what the code does. The [status table](status/) lists every area, and the "Next up"
section there gives the first open items of each.

A feature is **Done** when it works with tests. It is **Decided** when an accepted ADR settles how it works but
the code does not exist yet. It is **Open** otherwise.

## Stage 1: Foundations (built)

Built: the YAML content model with strict parsing, the scalar fields (text, textarea, number, boolean, select,
date, datetime, slug), repeatable fields with a maximum length, typed blocks, relations with declared targets,
filters and inline creation, refused deletion of referenced records, taxonomies, singletons, the schema change
gate, slug generation. Accounts with roles, grants per type and scope, field rules, API tokens, the audit
log, sign-in rate limits and the administrator reset command.

Open here: field labels, help text and editor visibility, slug uniqueness enforced by storage
(ADR 0038, 0039, decided), schema diffs, modular schema files.

## Stage 2: Editorial and media (media built)

Built: the media library with uploads, originals, metadata, focal point, non-destructive crop, derivatives
from presets, the card grid and the editor preview. Drafts, publish and unpublish, revision history, bulk
actions.

Open here: scheduled publication (ADR 0046, decided), approval before publishing, revision restore
with conflict detection, an inline upload inside relation pickers (builds on ADR 0025), file and
image fields that use the library (builds on ADR 0027).

## Stage 3: Locales and delivery (next)

Built: cursor paging, filtering and sorting on list reads.

Open here: localisation of fields and whole editions per type (ADR 0032, 0033, decided), lookup by slug
(ADR 0038, decided), `has_next` in list responses (ADR 0041, decided), signed webhooks (ADR 0035, decided),
and the conditional request and link headers of the API standards alignment (ADR 0049, decided).

Localisation comes before the delivery contract is final, because a locale changes what a read returns.

## Stage 4: Rich content (decided)

Open here: the rich text field (ADR 0030, decided), images, tables and embeds inside rich text (ADR 0031,
decided). They change the stored record format, so they follow stage 3, where the read contract is set.

## Stage 5: Integrations and operations

Open here: storage backends beyond SQLite (ADR 0008), sign-in with an identity provider (ADR 0047, decided),
a second factor and password reset by e-mail (ADR 0048, decided), content export for static sites and language
models (ADR 0037, decided), backup and restore, a container image, a health endpoint, outbound e-mail.

## Stage 6: Quality (runs alongside every stage)

The contract tests, the browser tests, the import rules, the lint policy, and the performance targets are
checked as each stage lands. Open here: browser tests for the main editorial flows and a shuffled test order in
the gate.

## Not in scope

umlaut does not render public pages or ship a site theme. Consumers render their own pages from the published
snapshots or the API.

Not planned under ADR 0051: GraphQL (ADR 0034 is superseded in part), full-text search over records (ADR 0036 is
superseded in part), and arbitrary filtering of records. Lists use declared access patterns instead.
