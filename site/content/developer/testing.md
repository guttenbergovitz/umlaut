---
title: "Testing"
description: "The test layers of umlaut and what each one protects."
weight: 40
---

| Layer | Where | What it protects |
| --- | --- | --- |
| Package tests | next to the code | behaviour of one package, named after the behaviour |
| Contract tests | `internal/httpapi` | every route is in `contracts/openapi.yaml`; responses match it |
| Architecture test | `internal/architecture` | the import rules between layers (ADR 0017) |
| Browser tests | `e2e/tests` | the admin flows in a real browser, against the real server |

Run everything with `task check`. It runs formatting, vet, the linter, the tests with the race detector and
the vulnerability check.

Browser tests need Node and the packages in `e2e/`: `cd e2e && npx playwright test`. The server they start
uses a scratch media folder under `e2e/test-results`.

Tests follow the order of ADR 0003: write the failing test first, see it fail, then write the code.
