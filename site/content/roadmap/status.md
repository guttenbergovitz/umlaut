---
title: "Status"
description: "Progress of every area against the parity list."
weight: 5
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. -->

| Area | Stage | Done | Total | Progress |
| --- | --- | ---: | ---: | ---: |
| Content model | 1 | 25 | 31 | 80% |
| Rich content | 4 | 4 | 7 | 57% |
| Localisation | 3 | 7 | 8 | 87% |
| Media | 2 | 10 | 13 | 76% |
| Editorial workflow | 2 | 14 | 18 | 77% |
| Access and administration | 1 | 18 | 22 | 81% |
| Delivery | 3 | 4 | 11 | 36% |
| Integrations and operations | 5 | 9 | 17 | 52% |
| Quality | 6 | 3 | 6 | 50% |

## Next up in each area

The first open items of every area, in the order of the parity list. Items that cite a decision are decided but not built.

### Content model

- Field placement and derived defaults
- Named and collapsible sections inside a tab
- Schema split across several files

### Rich content

- Table field
- Video and map embeds inside rich text
- Markdown authoring alongside structured rich text

### Localisation

- Localised list results without underfilling pages

### Media

- Low-quality placeholder preset
- Downloadable documents
- Private storage for uploads from public forms

### Editorial workflow

- Approval step before publication
- Retention period for the trash
- Recent changes on the dashboard

### Access and administration

- Record-level scope per action: none, own records, all records
- Collection-level permissions
- Command-line tools: start a new project

### Delivery

- Published OpenAPI 3.1 description, with generated client types
- Relation expansion in REST
- Sane API defaults and RFC 3339 timestamps everywhere

### Integrations and operations

- Deployable AWS serverless runtime (Lambda/IaC) wiring DynamoDB, S3 media, and snapshot publishing (templates written, never deployed)
- Measure DynamoDB RCU/WCU on real AWS before adding any in-memory TTL cache (ADR 0052, ADR 0053)
- Optional Git-backed content layer

### Quality

- Shuffled test order in the gate (the task exists; not yet part of `check`)
- Browser tests for the main editorial flows
- Fuzzing for parsers and input handling
