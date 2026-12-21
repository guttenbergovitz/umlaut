# 0016 Admin UI in the umlaut repository, rendered with templ

- Status: Proposed
- Date: 2026-12-21

## Context

The admin panel and internal tooling need server-rendered HTML in Go. A separate shared UI repository
was started with a plain `html/template` renderer. The team wants one renderer for Go, a boundary
that can be extracted later, and no separate release cycle yet.

## Options considered

### Option A: a separate UI repository now

- Benefits: shared early with other languages.
- Costs and risks: two release cycles and version pins before anything consumes it.

### Option B: templ inside umlaut, in a bounded package tree

- Benefits: typed components, one repository, one gate; the package can be moved out later.
- Costs and risks: templ adds a code generator and a dependency to the supply chain (SBOM).

### Option C: html/template

- Benefits: no generator, standard library.
- Costs and risks: no compile-time checks on components; more string-level errors.

## Decision

Option B. The UI lives under `internal/ui` (or a `ui/` tree) with templ components. It imports no
domain packages: it receives plain view values from handlers. Language-neutral assets (design
tokens, component specs, HTML fixtures) stay in the shared repository and are consumed, not
duplicated.

## Consequences

- templ is pinned as a tool and its generated files are committed, so the build needs no generator run.
- The UI boundary is enforced by a test that fails when a UI package imports a domain package.
- The existing `html/template` renderer in the shared repository is superseded for Go.
