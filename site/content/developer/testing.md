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

## Local AWS-like development

The AWS-first direction (ADR 0051) needs S3, DynamoDB, SQS and EventBridge. Run them locally with LocalStack:

```sh
task dev:up      # start LocalStack on port 4566
task dev:check   # confirm it answers and the development buckets exist
task dev:down    # stop it; data is kept in a volume
```

Use dummy credentials (`AWS_ACCESS_KEY_ID=test`, `AWS_SECRET_ACCESS_KEY=test`) and point the AWS CLI or SDK
at `http://localhost:4566`. The development buckets are `umlaut-dev-media` and `umlaut-dev-snapshots`.

LocalStack is for development and contract tests. It does not show real managed-service behaviour or cost,
so measure those on a real AWS account.
