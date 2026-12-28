---
title: "Status"
description: "Progress of every feature area against the parity list."
weight: 5
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. -->

| Area | Done | Total | Progress |
| --- | ---: | ---: | ---: |
| Content model | 27 | 32 | 84% |
| Rich content | 11 | 12 | 91% |
| Localisation | 7 | 8 | 87% |
| Media | 10 | 13 | 76% |
| Editorial workflow | 17 | 19 | 89% |
| Access and administration | 18 | 22 | 81% |
| Delivery | 4 | 11 | 36% |
| Integrations and operations | 9 | 17 | 52% |
| Quality | 3 | 6 | 50% |

## Next up in each area

The first open items of every area, in the order of the parity list. Items that cite a decision are decided but not built.

### Content model

- Schema change gate for breaking changes on DynamoDB (ADR 0010, ADR 0071)
- Schema split across several files
- Reusable content components

### Rich content

- Markdown authoring alongside structured rich text

### Localisation

- Localised list results without underfilling pages

### Media

- Low-quality placeholder preset
- Downloadable documents
- Private storage for uploads from public forms

### Editorial workflow

- Retention period for the trash
- Navigation menus managed as content

### Access and administration

- Record-level scope per action: none, own records, all records (tracked open work, needs ADR)
- Collection-level permissions (clarify scope against per-type grants above)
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
- Browser tests for the main editorial flows in CI (partial Playwright specs exist locally, some encoding pre-v0.39 search assumptions)
- Fuzzing for parsers and input handling
