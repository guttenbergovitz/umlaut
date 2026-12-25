---
title: "Status"
description: "Progress of every area against the parity list."
weight: 5
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. -->

| Area | Stage | Done | Total | Progress |
| --- | --- | ---: | ---: | ---: |
| Content model | 1 | 19 | 25 | 76% |
| Rich content | 4 | 3 | 4 | 75% |
| Localisation | 3 | 4 | 7 | 57% |
| Media | 2 | 8 | 13 | 61% |
| Editorial workflow | 2 | 11 | 18 | 61% |
| Access and administration | 1 | 17 | 22 | 77% |
| Delivery | 3 | 4 | 11 | 36% |
| Integrations and operations | 5 | 7 | 15 | 46% |
| Quality | 6 | 3 | 6 | 50% |

## Next up in each area

The first open items of every area, in the order of the parity list. Items that cite a decision are decided but not built.

### Content model

- Field placement and derived defaults
- Integer, e-mail, URL and multiple-select fields
- Schema split across several files

### Rich content

- Markdown authoring alongside structured rich text

### Localisation

- Localised list results without underfilling pages
- Write translations through the API and the editor (ADR 0056)
- Translations follow draft, publish and revisions (ADR 0056)

### Media

- Low-quality placeholder preset
- Inline upload inside editorial fields (ADR 0057)
- Insert images into rich text from the editor (ADR 0057)

### Editorial workflow

- Approval step before publication
- Retention period for the trash
- Open a draft in the consumer site from the editor (ADR 0058)

### Access and administration

- Record-level scope per action: none, own records, all records
- Collection-level permissions
- Password reset by e-mail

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
