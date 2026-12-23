---
title: "Status"
description: "Progress of every area against the parity list."
weight: 5
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. -->

| Area | Stage | Done | Total | Progress |
| --- | --- | ---: | ---: | ---: |
| Content model | 1 | 17 | 24 | 70% |
| Rich content | 4 | 0 | 4 | 0% |
| Localisation | 3 | 0 | 5 | 0% |
| Media | 2 | 7 | 12 | 58% |
| Editorial workflow | 2 | 7 | 13 | 53% |
| Access and administration | 1 | 14 | 22 | 63% |
| Delivery | 3 | 0 | 11 | 0% |
| Integrations and operations | 5 | 1 | 15 | 6% |
| Quality | 6 | 3 | 6 | 50% |

## Next up in each area

The first open items of every area, in the order of the parity list. Items that cite a decision are decided but not built.

### Content model

- Field labels, help text and editor visibility
- Field placement and derived defaults
- Slug uniqueness, enforced by storage

### Rich content

- Structured rich text, with a validated subset
- Images inside rich text
- Markdown authoring alongside structured rich text

### Localisation

- Locales declared in configuration
- Localisation policy per content type
- Translations stored as overlays on the base record

### Media

- Low-quality placeholder preset
- File and image fields that reference the library
- Inline upload and picker inside editorial fields

### Editorial workflow

- First and last publication times on each record, as RFC 3339 timestamps
- Optimistic concurrency: refuse a save over a newer version
- Approval step before publication

### Access and administration

- Custom roles, created without code changes (service and grants done; HTTP endpoints for roles and rules done)
- Record-level scope per action: none, own records, all records
- Collection-level permissions

### Delivery

- REST API: lists, reads, writes and publish
- Published OpenAPI 3.1 description, with generated client types
- Relation expansion in REST

### Integrations and operations

- Storage backends: SQLite (default local) and DynamoDB (AWS-first serverless, ADR 0051)
- Optional object storage for media (S3)
- Deployable AWS serverless runtime (Lambda/IaC) wiring DynamoDB, S3 media, and snapshot publishing

### Quality

- Shuffled test order in the gate (the task exists; not yet part of `check`)
- Browser tests for the main editorial flows
- Fuzzing for parsers and input handling
