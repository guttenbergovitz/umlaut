# ADR 0007: SQLite driver for the durable store

- **Status:** Proposed
- **Date:** 2026-12-20

## Context

ADR 0005 keeps records in memory for the proof of concept and requires a durable backend
before production. SQLite is the first backend. It needs a Go driver, and the driver
choice decides the cgo question, the size of the module graph, and cross-compilation. The
measurements are in `documentation/research/0001-sqlite-driver-spike.md`.

## Options considered

### Option A: `github.com/ncruces/go-sqlite3` (SQLite as WebAssembly)

- Benefits: no cgo. Four third-party packages in the binary. Small, direct API over
  `database/sql`.
- Costs and risks: the largest binary of the three (13.3 MB). An 18-module graph. The
  WebAssembly runtime adds a layer to debug.

### Option B: `modernc.org/sqlite` (SQLite translated to Go)

- Benefits: no cgo. The most widely used pure-Go SQLite.
- Costs and risks: 10 third-party packages in the binary and a 26-module graph, both
  larger than A. Generated code is large to review.

### Option C: `github.com/mattn/go-sqlite3` (SQLite in C)

- Benefits: the smallest graph and binary of the three. The most established driver.
- Costs and risks: requires cgo and a C toolchain. Static cross-compilation for each
  platform needs extra work, against the single-binary goal in ADR 0001.

## Decision (proposed)

Use option A. It keeps cgo out of the build and has the smallest set of third-party
packages in the binary of the pure-Go options. The binary size is the cost, and the
decision is revisited if size becomes a problem for users.

Accepting this ADR needs the team's agreement, because it trades binary size against
dependency count and build simplicity. Once accepted, implement behind the existing
`content.Repository` interface and run the same contract tests as the memory store.

## Consequences

- Cross-compilation stays simple: `CGO_ENABLED=0` builds on each platform.
- The binary grows by about 13 MB. Users see this in the release archive.
- Measurements are from one machine and one small workload. Repeat them on realistic data
  before the first release of the store.
