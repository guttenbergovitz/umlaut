---
title: "Status"
description: "Progress of every area against the parity list."
weight: 5
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. -->

| Area | Stage | Done | Total | Progress |
| --- | --- | ---: | ---: | ---: |
| Content model | 1 | 17 | 25 | 68% |
| Rich content | 4 | 0 | 8 | 0% |
| Localisation | 3 | 0 | 5 | 0% |
| Media | 2 | 7 | 12 | 58% |
| Editorial workflow | 2 | 6 | 17 | 35% |
| Access and administration | 1 | 13 | 22 | 59% |
| Delivery | 3 | 1 | 14 | 7% |
| Integrations and operations | 5 | 0 | 16 | 0% |
| Quality | 6 | 3 | 7 | 42% |

## Next up in each area

The first open items of every area, in the order of the parity list. Items that cite a decision are decided but not built.

### Content model

- Field labels, help text and editor visibility
- Field placement and derived defaults
- Slug uniqueness, enforced by storage

### Rich content

- Structured rich text, with a validated subset
- Tables in rich text
- Images inside rich text

### Localisation

- Locales declared in configuration
- Localisation policy per content type
- Translations stored as overlays on the base record

### Media

- Low-quality placeholder preset
- File and image fields that reference the library
- Inline upload and picker inside editorial fields

### Editorial workflow

- Changes made after publication stay as draft until published (not yet: an edit changes the live record at once)
- First and last publication times on each record, as RFC 3339 timestamps
- Optimistic concurrency: refuse a save over a newer version

### Access and administration

- Custom roles, created without code changes (service and grants done; HTTP endpoints for roles and rules done)
- Record-level scope per action: none, own records, all records
- Collection-level permissions

### Delivery

- GraphQL API: reads, lists and mutations
- REST API: lists, reads, writes and publish
- Published OpenAPI 3.1 description, with generated client types

### Integrations and operations

- Webhooks on content events, signed, with delivery history for administrators
- Full-text search over records and translations
- Storage backends: SQLite, PostgreSQL, MariaDB

### Quality

- Shared contract tests for PostgreSQL and MariaDB (ADR 0008 not decided yet)
- Shuffled test order in the gate (the task exists; not yet part of `check`)
- Browser tests for the main editorial flows
