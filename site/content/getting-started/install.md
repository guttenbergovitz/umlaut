---
title: "Install"
description: "Build the umlaut binary from source and run it locally with SQLite."
weight: 10
---

## Prerequisites

- Go at the version named on the `go` line of [`go.mod`](https://github.com/guttenbergovitz/umlaut/blob/main/go.mod).
- [Task](https://taskfile.dev) (`go install github.com/go-task/task/v3/cmd/task@latest` puts `task` in your Go bin directory).
- For the optional Docker demo: Docker with Compose.
- For browser tests or docs builds from source: Node/npm (for Playwright in `e2e/`) and Hugo (see [testing](../../developer/testing/)).

## Build from source

```sh
git clone https://github.com/guttenbergovitz/umlaut
cd umlaut
task build
bin/umlaut --version
```

`task build` writes `bin/umlaut` and stamps its version from `git describe --tags --always --dirty`. Official release tags are cut on `main`.

## Run with SQLite

No cloud account is needed. Keep records in a SQLite file so they survive restarts:

```sh
export UMLAUT_ADMIN_USERNAME=root
export UMLAUT_ADMIN_PASSWORD=choose-a-strong-password
bin/umlaut serve --schema contracts/content-types.example.yaml --db data/umlaut.db
```

Without `--db` (or without `--dynamodb-prefix`) records live in memory and are lost when the process stops. `data/umlaut.db` is created on start; keep `UMLAUT_MEDIA_PATH` (default `media/`) on persistent disk too if you upload files.

Continue with the [quick start](../quick-start/) to publish into a snapshot and build a page from it, or read [Deploying umlaut](../deploying/) for running behind HTTPS or on AWS.

## Try the container demo

With Docker installed, `task demo:up` starts umlaut on DynamoDB and S3 (LocalStack) plus a mail catcher. The panel is at <http://localhost:8088/admin/> (`demo` / `demo-password-local`), mail at <http://localhost:8025>. `task demo:prune` removes everything. The demo shows the editor and LocalStack storage — it is not a preview of Lambda or CloudFront behaviour.
