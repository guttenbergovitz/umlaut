---
name: go-idioms
description: Engineering instructions for writing, modifying and reviewing Go in umlaut, covering the 100 Go Mistakes list, idiomatic Go, tests, concurrency, and verification.
---

# Go engineering instructions

Apply these instructions when writing, modifying or reviewing Go.
Use only the sections relevant to the change.
Preserve existing project contracts and keep unrelated cleanup out of the diff.

## Before editing

1. Read the nearest module's `go.mod`, applicable workspace configuration,
   CI commands, callers and tests. Identify the minimum supported Go version.
2. State the observable outcome and the most likely failure case.
   For a bug, reproduce it with a failing test where feasible.
3. Identify who owns mutable data, who releases resources and what happens
   if work stops halfway. Resolve ambiguity from callers and tests
   before changing behaviour.

## Package and API design · #1–16, #42–47

- Prefer a small concrete implementation. Introduce a narrow interface
  at the consumer when it needs interchangeable behaviour.
  Return concrete types by default.
  Keep existing public interfaces compatible.
- Use generics when multiple types share an algorithm and its invariants.
  Confine `any` to genuinely dynamic boundaries.
  Validate dynamic input before passing it into domain code.
- Keep initialization explicit when it can fail or perform I/O.
  Pass dependencies through constructors.
  Keep helpers with the concept they implement.
- Define what the zero value means.
  A constructor alone cannot prevent `var x T`.
  If zero is invalid, reject it at the boundary where using it
  would cause harm. Test that path.
- Use unexported fields to enforce invariants.
  Expose meaningful operations.
  Check which methods embedding promotes before making a field anonymous.
- Use pointer receivers for mutation or identity.
  Check value receivers for shallow copies of shared state.
  Accept `io.Reader` or `io.Writer` when the caller can own the file.
- Return early on failure.
  Inspect nested `:=` for shadowed results, especially errors
  observed by deferred cleanup.
  Document exported behaviour, ownership and concurrency guarantees.

## Data and iteration · #17–41

- Check bounds before narrowing integers, multiplying durations
  or computing allocation sizes.
  Use explicit units and `0o` for octal.
  Define rounding and precision for domain quantities.
- Allocate length for indexed writes and capacity for append.
  Store the result of `append`.
  When returning a slice, decide whether the caller can mutate
  its backing array.
- Test alias-sensitive code with both spare and exhausted capacity.
  A full slice expression limits append reuse but still permits
  element mutation.
  Clone when independent storage is required.
  Deep-copy nested references only where isolation requires it.
- Copy small retained views of large buffers when retention matters.
  Clear obsolete pointer slots in custom in-place deletion code.
  Bound long-lived maps and caches.
- Use `len(s) == 0` for emptiness.
  Preserve nil versus empty when the wire contract distinguishes them.
  Use the two-result map lookup when zero is a valid value.
  Sort keys for deterministic output.
- To mutate slice elements, index the slice.
  In `for _, v := range xs`, `&v` points to the iteration variable.
  Use `&xs[i]` for the actual element.
  Check which construct a nested `break` exits.
- Distinguish byte offsets, Unicode code points and user-visible characters.
  Test multibyte input.
  Use `TrimPrefix` or `TrimSuffix` for literal tokens.
  Use cutset trimming only for sets of characters.

## Failure and cleanup · #45–54, #75–81

- Return errors for expected failures.
  Return literal `nil` for a successful error result.
  A typed nil pointer inside an interface can make `err != nil`.
- Include the operation and useful identifiers in errors.
  Use `%w` when callers should inspect the cause.
  Match with `errors.Is` or `errors.As`.
  Log once where the failure is handled.
- Register cleanup after successful acquisition.
  Scope per-item cleanup to a helper when a loop would retain
  open resources.
  Deferred arguments are evaluated at registration.
- Check finalization errors when they affect success,
  especially flush, close after writes and commit.
  Preserve the primary error if cleanup also fails.
  Explain intentional error discards where the reason is unclear.
- Process bytes returned by `Read` before handling a simultaneous error.
  Bound reads of untrusted data.
  For JSON, test missing fields, null, zero and large integers
  where meaningful.
  Reject trailing values for single-document protocols.
- Reuse HTTP clients.
  Set deadlines appropriate to the operation, including streaming.
  Check HTTP status separately from transport errors.
  Close response bodies on every successful transport path.
  Return after terminal handler responses.
- Reuse database pools.
  Pass context to queries.
  Close rows and check `rows.Err()` after iteration.
  Keep transaction operations on the transaction handle,
  defer rollback after begin and check commit before reporting success.

## Concurrency · #55–74

- Start sequentially.
  Introduce concurrency for a specific latency, throughput
  or lifecycle requirement.
  Bound active work and queued work against downstream capacity.
- For each goroutine, identify its owner, termination condition
  and how completion is observed.
  Trace cancellation while blocked on input, output and external I/O.
  Test the case where the consumer leaves early.
- Pass `context.Context` first for cancellable operations.
  Propagate caller deadlines and invoke derived cancel functions.
  Give detached jobs an explicit owner and independent termination policy.
- Assign channel closure to the party that knows all sends have finished.
  Check `ok` when closure matters.
  A closed input stays ready.
  Disable it with a nil channel or exit.
  Never assume `select` prioritizes cancellation.
- Use a mutex for shared invariants and channels for coordination
  or ownership transfer.
  Protect the entire check-and-update operation.
  Avoid leaking mutable references after unlocking.
  Keep callbacks and blocking I/O outside locks where possible.
- Avoid concurrent append to shared slices.
  Prefer independent result slots or one collector.
  Never copy a used synchronization primitive,
  including through a struct receiver.
- With manual WaitGroup accounting, register work before launch
  and defer completion inside the worker.
  For grouped failures, define sibling cancellation
  and wait for cleanup before returning.

## Version-sensitive checks

- With Go 1.22+ language semantics, loop variables declared by the loop
  are per iteration.
  Variables assigned with `=` can still be shared.
  Check captured pointers and backing storage separately.
  Avoid mechanical variable rebinding.
- With Go 1.23 timer semantics, unreachable timers can be collected.
  Check the main module and applicable runtime overrides
  before diagnosing a leak.
  Never poll timer readiness via channel length.
  Distinguish recurring allocation cost from retained memory.

## Verification · #82–100

1. Add focused regression tests.
   Use table cases for related boundaries.
   Synchronize concurrent tests with explicit events and bounded waits.
   Avoid sleeps as proof of completion.
   Use `httptest`, `testing/iotest` or fuzzing when they exercise
   the failure directly.

2. Format touched Go files with `gofmt`.
   Run the repository's checks.
   When no equivalent exists, run `go test ./...` and `go vet ./...`
   from each affected module.
   Respect documented integration-test prerequisites.

3. For shared state or lifecycle changes, run `go test -race ./...`
   where supported.
   Exercise cancellation and partial failure.
   Use `-shuffle=on` to investigate order dependence and record the seed.
   A clean race run covers only executed paths.

4. For performance claims, compare repeated before/after benchmarks
   with identical inputs and `-benchmem`.
   Keep unrelated setup outside timing and ensure the result is consumed.
   Profile the relevant workload before adding pooling, padding
   or GC tuning.
   For container workloads, record CPU quota and memory limit.

5. Inspect the final diff, including dependency changes.
   Prefer the standard library when it meets the contract.
   Justify new dependencies by the capability gained
   and check transitive impact.

## Reporting

- For implementation, report behaviour changed, checks actually run,
  failures or skipped checks and residual risk.
  Never claim an unexecuted check passed.
- For review, lead with concrete defects in severity order.
  Give file and line, triggering input or interleaving,
  observable impact and a minimal regression test.
  Label uncertain findings and separate optional style suggestions.
  A book reference alone is insufficient evidence of a defect.

## References

The numbers refer to Teiva Harsanyi's
[100 Go Mistakes and How to Avoid Them](https://100go.co/).

This is a selective engineering policy with additional workflow guidance.

For version-dependent behaviour consult:

- [Go 1.22 loop semantics](https://go.dev/doc/go1.22#language)
- [Go 1.23 timers](https://go.dev/wiki/Go123Timer)
