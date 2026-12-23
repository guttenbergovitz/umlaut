---
title: "Install"
description: "Build the umlaut binary from source."
weight: 10
---

umlaut is built from source with the Go toolchain named in `go.mod` and the [Task](https://taskfile.dev) runner.

```sh
git clone https://github.com/guttenbergovitz/umlaut
cd umlaut
task build
bin/umlaut --version
```

`task build` writes `bin/umlaut`. `bin/umlaut --version` prints the release version.

## Self-hosting with SQLite

No cloud account is needed. Keep records in a SQLite file so they survive restarts:

```sh
bin/umlaut serve --schema contracts/content-types.example.yaml --db data/umlaut.db
```

Without `--db`, records live in memory and are lost when the process stops. Back up the file like any other
database file. The same repository interfaces back the AWS deployment (ADR 0051), so a SQLite install
can move to another backend later without changing content or the API.
