# SQLite driver spike

- **Date:** 2026-12-20
- **Question:** Which SQLite driver should umlaut's durable store use (ADR 0007)?
- **Status:** Measured once on one machine. Not a benchmark.

## Method

Three throwaway modules, one per driver. Each opens an in-memory database, creates a
table, inserts 10,000 rows in one transaction, and runs a `LIKE` count. Each builds with
`go build` on darwin/arm64, Go 1.27.5. The spike code is not in the repository.

| Option | Driver version | cgo |
| --- | --- | --- |
| A | `github.com/ncruces/go-sqlite3` v0.39.0 (SQLite as WebAssembly) | no |
| B | `modernc.org/sqlite` v1.64.0 (SQLite translated to Go) | no |
| C | `github.com/mattn/go-sqlite3` v1.14.55 (SQLite in C) | yes |

## Results

| Option | Modules in graph | Third-party packages in binary | Binary size | Insert + query |
| --- | --- | --- | --- | --- |
| A | 18 | 4 | 13.3 MB | 10 ms |
| B | 26 | 10 | 9.3 MB | 13 ms |
| C | 2 | 1 | 6.3 MB | 18 ms |

## Reading the results

- Option A has the fewest third-party packages in the binary of the two pure-Go
  options. Its module graph is larger than C's but smaller than B's.
- Option A has the largest binary, because the SQLite engine is embedded as WebAssembly.
- Option C is the smallest and has the fewest modules, but it needs a C compiler and
  complicates static cross-compilation.
- Timings differ by milliseconds on one small workload. They do not decide the question.

## Not measured

- Concurrent writers, large databases, and query plans on realistic content.
- Behaviour under `go test -race`.
- Build time from a cold module cache.

Repeat the measurement with a realistic workload before the first release of the store.
