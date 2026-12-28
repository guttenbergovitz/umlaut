---
title: "Quality"
description: "4 of 6 done."
weight: 90
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Shared contract tests for every storage backend (memory, SQLite, and DynamoDB against LocalStack — LocalStack suites run outside CI today), for content, identity and forms
- [x] Race detector in the gate
- [ ] Shuffled test order in the gate (the task exists; not yet part of `check`)
- [x] Vulnerability scan in the gate
- [x] Browser tests for the main editorial flows in CI against SQLite (Playwright `playwright` job: auth, CRUD/publish/trash, title search, relations/drawers, media, concurrent-editor conflict, approval, editor block page with image and relation, translations, 390 px layout)
- [ ] Fuzzing for parsers and input handling
