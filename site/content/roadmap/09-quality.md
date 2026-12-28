---
title: "Quality"
description: "3 of 6 done."
weight: 90
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Shared contract tests for every storage backend (memory, SQLite, and DynamoDB against LocalStack — LocalStack suites run outside CI today), for content, identity and forms
- [x] Race detector in the gate
- [ ] Shuffled test order in the gate (the task exists; not yet part of `check`)
- [x] Vulnerability scan in the gate
- [ ] Browser tests for the main editorial flows in CI (partial Playwright specs exist locally, some encoding pre-v0.39 search assumptions)
- [ ] Fuzzing for parsers and input handling
