# ADR 0001: Go as the implementation language

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

umlaut is a new content management system with the same product shape as Seder: a
headless CMS with a YAML content model, editorial workflow, REST and GraphQL access,
and a single binary. Seder is written in Rust. The team wants a smaller dependency
footprint, fast builds, and a dependency graph that is easy to audit.

## Options considered

### Option A: Go

- Benefits: fast compilation. The standard library covers HTTP, JSON, TLS, SQL
  interfaces, templates and testing. `govulncheck` reports only vulnerabilities
  that the code reaches. Goroutines make background workers simple.
- Costs and risks: no sum types and no exhaustive `match`. Errors and nil values
  are checked by convention and by linters, not by the compiler.

### Option B: Rust

- Benefits: compile-time enforcement of states and policies. Lower memory use.
  Seder already exists in Rust.
- Costs and risks: slow builds in a large dependency graph. A larger transitive
  dependency tree to audit. Async adds a second programming model.

## Decision

Use Go 1.27 and the latest stable patch release. The module pins the toolchain
in `go.mod`.

The compile-time guarantees Rust gives are replaced by:

- `golangci-lint` with `shadow`, `errorlint`, `bodyclose`, `noctx` and
  `contextcheck` in the `task check` gate;
- table-driven tests for every policy and state transition;
- `.agents/skills/go-idioms/SKILL.md`, which agents read before writing Go.

## Consequences

- Dependencies stay few. Each new module needs a reason and an entry in the ADR or
  the commit message.
- The SBOM stays small, and `govulncheck` runs in every gate.
- Policy and schema logic is covered by tests that name the rule they check, since
  the compiler will not catch a missing case.
