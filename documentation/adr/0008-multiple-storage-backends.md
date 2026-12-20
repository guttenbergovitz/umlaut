# ADR 0008: Multiple storage backends behind one repository contract

- **Status:** Proposed
- **Date:** 2026-12-20

## Context

umlaut needs SQLite for small installations, and PostgreSQL and MariaDB for larger ones.
ADR 0005 defines the repository interface, and ADR 0007 chose the SQLite driver. Each new
backend adds a driver, SQL that differs between engines, and tests that need a running
server.

## Options considered

### Option A: One backend, chosen at build time

- Benefits: one code path. Simplest test setup.
- Costs and risks: operators cannot pick the database they run. Rejected by the requirement.

### Option B: One interface, one implementation per backend, one shared contract suite

- Benefits: every backend passes the same tests in `internal/content/contracttest`. A
  backend is one package. Operators choose with a flag.
- Costs and risks: SQL differs per engine (placeholders, upsert syntax, JSON types). Each
  backend needs a live server for its tests.

### Option C: An ORM or query builder shared by all backends

- Benefits: less SQL per backend.
- Costs and risks: a large dependency, which conflicts with ADR 0001. Hides the
  differences the contract suite is meant to catch.

## Decision (proposed)

Use option B.

- One package per backend under `internal/store/`: `sqlitestore` (accepted), `pgstore`,
  `mariastore`. Each implements `content.Repository` and nothing else.
- Each backend runs `contracttest.Run` in its own test file.
- Record data is stored as JSON text in every backend, so the contract does not depend on
  engine-specific JSON types.
- Tests that need a server are skipped unless the environment provides a DSN, for example
  `UMLAUT_TEST_POSTGRES_DSN` and `UMLAUT_TEST_MARIADB_DSN`. Skipped tests are reported as
  skipped, never as passed. A separate Taskfile target runs them against local containers.
- Driver choice is made per backend in a follow-up ADR. Candidates are pure Go drivers,
  keeping cgo out of the build (ADR 0001).

## Consequences

- Adding a backend means a package, a driver, and a test file that calls the contract
  suite. No change to the handler or the service.
- The contract suite must describe behaviour, not SQL. Any gap found in one backend is a
  gap in the suite, and is fixed there for all backends.
- Each driver adds modules to the graph. The module-graph size is checked when a driver is
  added, as it was for SQLite (ADR 0007).
- Full test runs need Docker or local servers. The default `task check` runs without them.
