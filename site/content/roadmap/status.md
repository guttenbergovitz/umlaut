---
title: "Status"
description: "Progress of every area against the parity list."
weight: 5
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. -->

| Area | Stage | Done | Total | Progress |
| --- | --- | ---: | ---: | ---: |
| Content model | 1 | 19 | 24 | 79% |
| Rich content | 4 | 3 | 4 | 75% |
| Localisation | 3 | 0 | 5 | 0% |
| Media | 2 | 8 | 12 | 66% |
| Editorial workflow | 2 | 9 | 13 | 69% |
| Access and administration | 1 | 15 | 22 | 68% |
| Delivery | 3 | 2 | 11 | 18% |
| Integrations and operations | 5 | 4 | 15 | 26% |
| Quality | 6 | 3 | 6 | 50% |

## Next up in each area

The first open items of every area, in the order of the parity list. Items that cite a decision are decided but not built.

### Content model

- Field placement and derived defaults
- Schema split across several files
- Reusable content components

### Rich content

- Markdown authoring alongside structured rich text

### Localisation

- Locales declared in configuration
- Localisation policy per content type
- Translations stored as overlays on the base record

### Media

- Low-quality placeholder preset
- Inline upload and picker inside editorial fields
- Downloadable documents

### Editorial workflow

- Approval step before publication
- Soft delete (trash) with a retention period
- Signed preview URLs so a separate frontend can show drafts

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
