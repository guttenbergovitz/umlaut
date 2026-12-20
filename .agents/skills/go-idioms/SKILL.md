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

## Values and types

- Know the zero value of every type you use. `nil` slices and maps read and append
  safely; a nil map panics on write. Use `make` or a literal before writing to a map.
- Do not rely on `nil` vs empty slice differences unless the API contract says so.
  JSON encodes them differently: `null` vs `[]`. Decide once, at the boundary.
- `append` may share a backing array. When you take a sub-slice and then append to
  either, copy first if the two must not interfere.
- A small sub-slice keeps a large backing array alive. Copy the part you keep.
- Integer types overflow silently. Check ranges at input boundaries. Do not use `float`
  for money; use integer minor units.
- `len` of a string is bytes. Iterate with `range` for runes, and do not index a
  string as if each index were a character.
- Use `time.Duration` for durations. Write `5 * time.Second`, never `5000`.

## Control flow

- `range` copies each element into the loop variable. Modifying the copy does nothing;
  index the slice or use a pointer when you mean to change it.
- Map iteration order is random. Sort keys when output must be stable.
- `break` inside `switch` or `select` leaves only that construct. Use a label when you
  mean the loop.
- Do not `defer` inside a loop that runs many times. Wrap the body in a function.
- Since Go 1.22 each loop iteration has its own variable. Do not add copies such as
  `v := v` to work around the old behaviour.

## Shadowing and naming

- `:=` in an inner block creates a new variable. A shadowed `err` is the most common
  silent failure. The `shadow` vet check reports it; fix the finding, do not suppress it.
- Keep names short where the scope is short and descriptive where it is wide.
- Receiver names are short and consistent across the methods of one type.
- Initialisms keep one case: `URL`, `ID`, `HTTPServer`, not `Url` or `Id`.
- Package names are short, lowercase, and do not repeat the package path. Avoid
  `util`, `common` and `helpers`.

## API design

- Do not add a getter or setter that only forwards a field. Export the field or give
  the method a behaviour.
- Do not return an interface from a constructor unless the concrete type must stay
  hidden. Return the concrete type.
- `any` tells the reader nothing. Use a specific type or a small interface.
- Use functional options for optional configuration with more than two settings.
  Use a config struct otherwise.
- Generics are for code that is the same for many types. Do not use them when one type
  is enough.
- Document every exported identifier with a comment that starts with its name.

## Methods

- Mixing value and pointer receivers on one type confuses callers and the method set.
  Use a pointer receiver for any type that has one, unless the type is tiny and
  immutable.
- Do not copy a value that contains a `sync.Mutex` or `sync.WaitGroup`. `go vet`
  reports copies; pass a pointer.
- Calling a method on a nil pointer is legal. Check for nil inside the method only when
  nil is a valid state.

## Errors in practice

- Error strings start lowercase and have no trailing punctuation. They are read inside
  other messages: `load config: open x: no such file`.
- Do not return an error and a value that is meaningless when the error is set. Return
  the zero value.
- Do not log an error and also return it. Do one or the other, at one level.
- An `error` return wrapped in `%w` twice, or matched with `==`, breaks `errors.Is`.
  Use `errors.Is` and `errors.As` on the wrapped chain.
- `defer f.Close()` on a writer discards the close error. For files you wrote, check
  the error from `Close`.
- A `nilerr` finding means a `nil` check returns `nil` where an error was expected.
  Check the logic, do not suppress it.

## Concurrency in practice

- `sync.WaitGroup.Add` runs before the goroutine starts, not inside it.
- A nil channel blocks forever. In a `select`, a nil channel disables that case; use it
  on purpose or not at all.
- `time.After` in a loop creates a timer each pass that is not released until it fires.
  Use one `time.Timer` and `Reset` it, or `time.NewTicker`.
- Unbounded goroutines per request are a leak under load. Bound them with a semaphore
  channel or `errgroup.SetLimit`.
- Do not store a `context.Context` in a struct. Pass it.

## Standard library in practice

- `http.Client{}` with no `Timeout` waits forever. Set a timeout or a context deadline
  on every outbound request.
- Close `http.Response.Body` on every path, including non-2xx responses, and drain it
  before close when you want the connection reused.
- `sql.Rows` must be closed, and `rows.Err()` checked after the loop.
- `json` encodes only exported fields. A field with `omitempty` is omitted when zero,
  which may not be what the contract says.
- Use `http.NewRequestWithContext`, not `http.NewRequest`, so cancellation reaches the
  request.

## Testing and performance

- Benchmarks need `b.ResetTimer()` after setup and `b.ReportAllocs()` to be useful.
- Do not measure without a profile. Run `go test -cpuprofile` or `pprof` first.
- A test that depends on wall-clock time is flaky. Inject the clock.
- Run `go test -race` for everything that touches goroutines, and keep `-count=1` so
  results are not cached.
- Allocations on hot paths are a design question, not a micro-optimisation. Fix the data
  structure before rewriting the loop.
