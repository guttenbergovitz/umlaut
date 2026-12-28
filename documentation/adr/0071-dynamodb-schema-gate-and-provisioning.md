# ADR 0071: DynamoDB schema gate and explicit provisioning

- **Status:** Proposed
- **Date:** 2026-12-28

This proposal extends ADR 0010 (schema change gate), ADR 0039 (slug claims) and ADR 0052
(declared access patterns) to operational parity on DynamoDB. It takes effect only when the
owner changes the status to `Accepted` (decision gate `umlaut-6ow`; implementation task
`umlaut-ic8.4`). Evidence is in
`documentation/research/0002-architecture-and-roadmap-review-2026-12-28.md`.

## Context

ADR 0010 requires refusing to start on breaking model changes unless explicitly accepted.
`cmd/umlaut/serve.go` implements `gateModel` only for SQLite (`--db`). On `--dynamodb-prefix`
the applied model is never stored, `schema.Diff` never runs, and `--accept-schema-change` has
no effect, while `parity.md` lists "Schema change gate for breaking changes" as done without a
backend qualifier.

DynamoDB tables and GSIs are also managed imperatively from developer machines: `deploy/README.md`
step 4 instructs running `go run ./cmd/umlaut serve --schema ... --dynamodb-ensure-tables` locally
and stopping it with Ctrl-C once listening, and new access patterns on existing collections
require adding an index by hand. Running a full HTTP server just to create cloud tables mixes
provisioning with serving and encourages pointing developer laptops at production data.

Finally, Lambda runs with `--skip-startup-sync` (`deploy/run.sh`). That flag skips both
`SyncPublic` and `ClaimExisting` (`syncStored`). Avoiding a full-table scan on cold start is
correct, but today there is no production deployment step that re-claims slugs or reconciles
public snapshots after a model or data change; docs suggest running a local server with
`--snapshot-s3` against the cloud tables.

## Options considered

### Option A: One-shot CLI subcommands for schema apply/sync, sharing the model gate logic

Add non-HTTP subcommands, e.g. `umlaut schema apply --schema ... --dynamodb-prefix ...` and
`umlaut schema reconcile ...` (or flags on `serve` that exit without binding a port). Store the
applied model YAML in a dedicated item in the DynamoDB identity/config table (and reuse
`schema.Diff` + `AppliedModel` contract methods). Provision tables and GSIs using the existing
`EnsureTables`/index code, wait for GSI backfills or report them explicitly, and run
`ClaimExisting` and/or `SyncPublic` only when asked.

- Benefits:
  - Reuses existing Go repository/index code and unit/LocalStack tests; no second
    table-definition language to keep in sync with `schema.Model`.
  - Runs non-interactively in CI/CD with deployment credentials (or as a one-off command
    invocation), with no listening HTTP port and no effect on Lambda cold-start latency.
  - DynamoDB gets the exact ADR 0010 baseline semantics (compare on start, save baseline only
    after the server is built successfully).
- Costs and risks:
  - DynamoDB limits (one GSI create/delete operation in flight per table, online index backfill
    time) must be surfaced clearly as errors or wait states, not hidden behind a flag.
  - Provisioning still needs an IAM principal with `CreateTable`/`UpdateTable` — kept out of the
    runtime Lambda role, which continues to do item-level operations only.

### Option B: Generate and deploy DynamoDB tables/GSIs via CloudFormation from the model YAML

Render CloudFormation resources from the content model during packaging (`aws cloudformation
deploy`) instead of calling `CreateTable` from Go.

- Benefits: tables/GSIs are declarative, drift-visible and managed by the same stack lifecycle
  as the Lambda function; stack rollback/IAM review fits existing deploy tooling.
- Costs and risks:
  - Each collection currently lives in its own table with model-specific GSIs and item
    attributes; CloudFormation GSI updates on large tables and removing obsolete GSIs need
    careful deployment ordering. Generating CFN from YAML is an extra template-generation layer
    in addition to `EnsureTables` already used by LocalStack and demo environments.

### Option C: Keep local `serve --dynamodb-ensure-tables` and per-start best-effort sync

- Benefits: no code change.
- Costs and risks: schema-breaking changes can silently corrupt or misread DynamoDB records;
  developers run a web server bound to their laptop against production tables; slug claims and
  public snapshots drift after Lambda deployments.

## Decision

Proposed: **Option A**, with a small ADR 0010 refactor so both stores share one gate contract:

1. Define an `AppliedModelStore` port (or shared interface over `sqlitestore.Store` and the
   DynamoDB store) with `AppliedModel` and `SaveAppliedModel` and a `gateModel` helper that
   works for either repository. On DynamoDB store the baseline YAML as an item in the identity
   table (reserved key space, never a collection table partition).
2. Keep startup gate behaviour on every backend: breaking `schema.Diff` refuses startup unless
   `--accept-schema-change` is passed (or an explicit stack parameter/env `UMLAUT_ACCEPT_SCHEMA_CHANGE=true`
   on Lambda for a planned deploy). Baseline is saved only after `buildApp` succeeds. Lambda
   cold starts still do **not** create tables or run full sync.
3. Add explicit non-HTTP CLI commands for operations work:
   - `umlaut schema apply` (ensure tables and declared GSIs for the model, report index
     backfill state, apply the schema gate with optional `--accept-breaking` and save baseline);
   - `umlaut schema reconcile` (rebuild slug claims via `ClaimExisting` and write public copy via
     `SyncPublic`, under the installation write lock so concurrent editors cannot race it).
   These commands can run from a release machine or CI job with deploy credentials, or inside a
   one-off Lambda invocation with an explicit command payload — never on every cold start.
4. `--dynamodb-ensure-tables` on `serve` is retained for local/dev (`task demo:up`) convenience
   only and documented as such in `deploy/README.md`.

## Consequences

- DynamoDB identity/config table gains one well-known item for the applied model baseline;
  repository contract tests gain `AppliedModel` cases run against memory (if applicable),
  SQLite and LocalStack DynamoDB.
- Runtime Lambda IAM stays free of `CreateTable`/`UpdateTable`; only the deploy/provision
  principal gets table-creation permissions.
- `deploy/README.md` step 4 and schema-change procedure are rewritten once implemented to use
  `umlaut schema apply` and `umlaut schema reconcile` instead of Ctrl-C on a local server.
- Follow-up: `umlaut-ic8.4` (blocked by ADR acceptance `umlaut-6ow`); LocalStack contract tests
  run in CI via `umlaut-86v`.
