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

Next: [quick start](../quick-start/).
