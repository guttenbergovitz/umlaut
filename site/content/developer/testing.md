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

Run `task check` for formatting, `go vet`, the pinned linter, tests with the race detector and the vulnerability
scan. **`task check` alone runs neither LocalStack nor Playwright suites. CI runs them in its `localstack` and
`playwright` jobs.**

Browser tests: `task test:e2e` (or `cd e2e && npm ci && npx playwright install chromium && npx playwright test --project=chromium`).
Each run starts a fresh SQLite file and temporary media folder in a system temp directory, using
`e2e/content-types.yaml` (blocks with image and relation, translations into Polish, approval on Announcements).

To run DynamoDB and S3 suites against LocalStack (start it with `task dev:up` first):

```sh
task dev:test-dynamo   # sets UMLAUT_DYNAMODB_ENDPOINT and runs Dynamo tests
task dev:test-s3       # runs S3 media store and snapshot tests
```

For documentation site changes: `task docs:generate` regenerates roadmap, endpoint, ADR list and architecture
pages, and `task docs:build` builds Hugo at the version pinned in `.hugo-version` (enforced by a precondition).
CI has a separate `docs` job for the Hugo build and checking generated files are in sync.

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

## Try it in containers

```bash
task demo:up       # umlaut, LocalStack (DynamoDB, S3) and a mail catcher
task demo:down     # stop; the data is lost
task demo:prune    # also remove the volumes, network and built image
task local:prune   # the demo and the development LocalStack, data included (asks first)
```

The demo has its own content model, `docker/demo/content-types.yaml`, with every field type, translations into Polish and
page sections. `docker/demo/seed.sh` adds sample records to an empty demo. A contact form is served and its mail is
caught at `http://localhost:8025`. `announcements` need approval: create an editor account under Users, write and ask for
review as that editor, and approve as `demo`.

| Address | What |
| --- | --- |
| http://localhost:8088/admin/ | panel, `demo` / `demo-password-local` |
| http://localhost:8025 | every mail the server sends |
| http://localhost:4577/umlaut-demo-public | the published copy |

The credentials are public, so the ports listen on this machine only. The stack shows nothing about Lambda or
CloudFront.

LocalStack is for development and contract tests. It does not show real managed-service behaviour or cost,
so measure those on a real AWS account.
