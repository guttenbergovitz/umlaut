---
name: go-idioms
description: Apply idiomatic Go error handling, context, concurrency, interface, testing and dependency practices in umlaut.
---

# Go idioms

Use this guidance when writing or reviewing Go code in umlaut. Run `task check`
after every change. Treat a failing gate as a failing change.

## Errors

- Check every error where it occurs. Do not discard one with `_` unless the
  reason is written next to it.
- Wrap with `%w` when a caller may need to inspect the cause, and add context
  that names the operation: `fmt.Errorf("load config %s: %w", path, err)`.
- Compare with `errors.Is` and extract with `errors.As`. Do not match error
  strings.
- Return errors from library code. Do not `panic` for expected failures. Reserve
  `panic` for programmer errors that cannot be recovered from, such as an
  impossible internal state, and say why in a comment.
- Keep the happy path at the left margin: handle the error and return early.

## Context

- Take `ctx context.Context` as the first parameter of any function that does
  I/O, waits, or may run for a long time. Do not store a context in a struct.
- Pass the caller's context down. Do not replace it with `context.Background()`
  inside a request or command path.
- Respect cancellation in loops and blocking calls: `select` on `ctx.Done()`.

## Concurrency

- Every goroutine needs an owner that starts it, knows when it stops, and can
  wait for it. A goroutine with no way to stop is a leak.
- The sender closes a channel, never the receiver. Close each channel once.
- Protect shared state with a `sync.Mutex` next to the data it guards. Document
  what the lock covers when that is not obvious from the struct.
- Run `go test -race`. A race report is a bug, even if the test passes.
- Prefer a plain function call over a goroutine. Add concurrency only when the
  work is independent, and measure when performance matters.

## Interfaces and types

- Define an interface where it is used, not where the type is implemented. Keep
  it small: one to three methods.
- Accept interfaces and return concrete types.
- Do not add an interface for a single implementation until a second one or a
  test needs it.
- Use the zero value where it is useful. Use constructors only when the zero
  value is not safe.

## Packages and structure

- Commands live in `cmd/<name>`. Code that other packages should not import
  goes under `internal/`.
- Keep `main` thin: parse arguments, call a `run` function that returns an error,
  and exit once.
- No package-level mutable state and no work in `init()` beyond registration.
  Pass dependencies explicitly.

## Testing

- Use table-driven tests when several cases share one assertion.
- Call `t.Helper()` in helpers, and use `t.TempDir()` for files.
- Test behaviour through exported functions where possible. Do not test private
  details that the next refactor will change.
- Tests use only the standard `testing` package unless the team approves a new
  dependency.

## Dependencies and supply chain

- Prefer the standard library. Add a module only when it removes real work, and
  say what it replaces in the commit message.
- Each new dependency adds to the SBOM and to the `govulncheck` surface. Check
  the license and the maintenance record before adding it.
- Keep `go.mod` tidy with `go mod tidy`. Do not commit a `replace` directive
  unless it is temporary and explained.
- Keep the `go` line in `go.mod` at the latest stable patch release. A toolchain
  update is its own change.

## Formatting and vet

- `gofmt` is the only formatter. Do not hand-format.
- `go vet` findings are bugs until shown otherwise.
