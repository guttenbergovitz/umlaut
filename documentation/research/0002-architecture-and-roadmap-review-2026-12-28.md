# 0002 Architecture and roadmap review — 2026-12-28

Date: 2026-12-28
Question: How good is the current umlaut implementation, is its direction (AWS-first serverless,
static public plane) coherent, what is the real state of the roadmap, and what should come next?

This is a dated review snapshot. Per `documentation/README.md` it is not edited after the fact;
follow-up reviews get a new numbered note, and live status stays in `documentation/product/roadmap.md`,
`documentation/product/parity.md` and beads (`bd`).

## Method and what was actually run

- Read: `AGENTS.md`, `README.md`, `Taskfile.yml`, `documentation/product/{roadmap,parity,editorial-surface}.md`,
  `documentation/architecture/overview.md`, ADR 0009, 0010, 0016, 0017, 0038, 0040, 0044, 0050–0067, 0068,
  `deploy/{README.md,lambda.yaml,public-snapshot.yaml,run.sh}`, `cmd/umlaut/{serve,aws,lambda}.go`,
  `internal/content/{service,publisher,revcheck,revisions}.go`, `internal/snapshot/*.go`,
  `internal/media/*.go`, `internal/httpapi/{routes,handler}.go`, `internal/architecture/layers.go`,
  `internal/store/dynamostore/*_test.go`, `e2e/` specs, `.github/workflows/*.yml` and `scripts/roadmap.sh`.
- Ran `task check` on `develop` at `0953b76` — **passed**: `gofmt`, `go vet`, `golangci-lint v2.16.0`
  (0 issues), `go test -race -count=1 ./...` (all packages ok) and `govulncheck@v1.11.0` (0 vulnerabilities).
- Ran read-only git and `bd` inspection (`git rev-list`, `git describe --tags`, `bd ready --json`,
  `bd children`, `bd list`, `bd blocked`).
- **Not run:** LocalStack-backed DynamoDB/S3 tests, Playwright browser tests, real AWS deployment,
  real OIDC provider sign-in. Code findings below were verified by reading the cited lines, not by
  executing the AWS or browser suites.

## Codebase shape at review time

- ~38,000 non-test Go lines and ~19,500 test Go lines across `internal/` and `cmd/`.
- `internal/admin` is the largest area (~15.2k code lines including generated `*_templ.go`, ~5.4k
  test lines). Largest hand-written non-test files: `internal/schema/schema.go` (965),
  `internal/admin/editor.go` (819), `internal/content/service.go` (813),
  `internal/store/dynamostore/identity.go` (785).
- 69 ADR files before this review (0069–0072 added by it); `contracts/openapi.yaml` (~1182 lines)
  with contract response validation via `kin-openapi`.
- Beads before review cleanup: 170 issues (33 open, 2 in_progress with expired December leases,
  4 blocked). Four overlapping epics (`tdt`, `1ro`, `qah`, plus legacy parity `y57`) competed for
  priority alongside form epic `8xo`.

## Findings (severity order for the product goal)

### 1. Public plane promise is not yet closed: public media still requires the CMS server

- ADR 0051: visitors receive only static files (snapshots and media) in S3 via CloudFront; no Lambda
  or database on the public path.
- Code today: `internal/snapshot/snapshot.go` writes JSON, Markdown, indexes, `manifest.json` and
  `llms.txt` only. Public image/file routes `GET /media/{id}/{file}` and derivatives
  (`internal/media/media.go:197-213`, `internal/media/derivative.go:55`) are served by the Go server
  from originals in private `MediaBucket` (`deploy/lambda.yaml` sets `BlockPublic*`/`RestrictPublicBuckets`)
  with derivative cache in local disk (`/tmp/media` on Lambda via `cmd/umlaut/serve.go:506-522`).
- Consequence: a static site on S3/CloudFront either has no working image URLs or points visitors at
  the editor Lambda Function URL — invoking CMS code per public image view and regenerating
  derivatives on cold containers.
- Related: `examples/static-site` renders fields as a `<dl>` with nested values JSON-encoded
  (`examples/static-site/build.go:96-125`); it does not render blocks/sections, rich text HTML,
  image variants or relation labels/links, so snapshot sufficiency for a real page is unproven.
- Tracking: Proposed ADR 0069, bead `umlaut-ic8.2` (implementation), `umlaut-8wq` (consumer proof).

### 2. Snapshot sync is O(N) S3 I/O inside the global write lock and has no durable retry

- `Publish` (`internal/content/service.go:297-328`), `Unpublish` and `Trash` hold `s.lock` across
  `syncPublic` (`internal/content/publisher.go:24-37`). `syncPublic` calls `repo.List` (whole type,
  decoded, filtered in Go) and `Publisher.Sync` (`internal/snapshot/snapshot.go:63-106`) rewrites
  every live record's `.json` + `.md` plus locale objects, lists S3 and rewrites manifest/llms.txt.
- On DynamoDB `s.lock` is one installation-wide leased item with a 60 s lease not renewed
  (ADR 0054); Lambda timeout is 30 s (`deploy/lambda.yaml:146`).
- `ErrPublicCopy` (`publisher.go:13`) is returned after the DB write already committed and tells the
  caller to publish again. A timeout or partial S3 failure leaves mixed public objects with no
  automatic background reconciliation.
- Tracking: Proposed ADR 0070, bead `umlaut-ic8.3`.

### 3. DynamoDB (the target AWS backend) lacks schema-change gating, clean provisioning and CI gating

- `gateModel` runs only in the SQLite `--db` branch (`cmd/umlaut/serve.go:108-122`, `398-422`).
  DynamoDB startup (`serve.go:126-137`) stores no applied model baseline, runs no `schema.Diff`, and
  ignores `--accept-schema-change` — partial implementation of ADR 0010 despite `parity.md` marking
  the gate `[x]`.
- Provisioning today: `deploy/README.md` tells the operator to run a local HTTP server
  (`go run ./cmd/umlaut serve ... --dynamodb-ensure-tables`) against AWS and press Ctrl-C, and to add
  new GSIs by hand. Runtime Lambda IAM intentionally has no `CreateTable` (`deploy/lambda.yaml`),
  so a new collection without manual table creation fails at runtime.
- `--skip-startup-sync` on Lambda (`deploy/run.sh`) skips both `SyncPublic` and `ClaimExisting`
  (`cmd/umlaut/serve.go:159-163`, `318-331`); there is no standalone CLI reconcile step, so docs
  again suggest running a local server with `--snapshot-s3` against cloud tables.
- CI: `.github/workflows/ci.yml` runs only `task check`, which skips DynamoDB/S3 tests without
  `UMLAUT_DYNAMODB_ENDPOINT` / `UMLAUT_S3_ENDPOINT`. Shared contract suites DO exist for DynamoDB
  (`content_contract_test.go`, `identity_contract_test.go`, including forms and identity sub-suites)
  and pass/skips cleanly locally, but nothing runs them on PRs or merges.
- Tracking: Proposed ADR 0071 / bead `umlaut-ic8.4`; CI bead `umlaut-86v`; parity qualifier updated.

### 4. Accepted ADRs and REST code diverge on partial updates and slug lookup

- ADR 0040 (Accepted) states updates are JSON Merge Patch and "Full replacement is not offered".
  Code registers only `PUT /api/v1/{type}/{id}` (`internal/httpapi/routes.go:23`,
  `internal/httpapi/handler.go` `update`) doing full `svc.Update` (protected role fields preserved);
  no `merge-patch` handling exists. `ETag`/`If-Match` and 412 on `ErrRevisionMismatch`
  (`handler.go:682-683`) and hidden/read-only field rules DO exist. `parity.md:148` is unchecked.
- ADR 0038 (Accepted) specifies `GET /api/v1/{type}/by-slug/{slug}` with `locale` and published-only
  semantics including old-slug resolution until next publish. `routes.go` has no such route;
  `parity.md:151` is unchecked. Slug uniqueness and claims are implemented.
- Tracking: bead `umlaut-32q` (implement PATCH merge-patch contract-first or amend ADR 0040 via new
  ADR), bead `umlaut-w2f` (implement ADR 0038 route or amend ADR).

### 5. Editor write-safety residuals and DynamoDB claim atomicity

- `umlaut-ap5` (open): service supports `ExpectRevision` (`internal/content/revcheck.go`) and REST
  passes `If-Match` (`handler.go`), and panel Save pins via `internal/admin/overwrite.go:33`, but panel
  standalone Publish, Discard and Restore do not pass the expected draft revision. Still an open bug.
- `umlaut-3ip` (open): on DynamoDB slug claims are written before the record update and compensated
  best-effort on failure (not one `TransactWriteItems`); ADR 0039 locale/trash scopes incomplete.
  Raised from P3 to P1 during this review.

### 6. Lambda edge, secrets, OIDC, forms and mail differ from ADR 0051's deployment assumptions

- `deploy/lambda.yaml` exposes Function URL `AuthType: NONE` with `Principal: "*"` and no WAF. ADR
  0051 says editor plane behind WAF; AWS WAF cannot attach directly to Lambda Function URLs.
- Secrets are plain `NoEcho` CFN string parameters mapped to Lambda environment variables. All
  `UMLAUT_OIDC_*` variables (`internal/oidc/config.go:16-21`) are missing from Function `Environment`,
  so OIDC needs manual post-deploy edits (also noted in `deploy/README.md`).
- Public form `POST`s (`cmd/umlaut/serve.go:209`) share the Function URL with the editor panel and API.
  ADR 0059 deliberately put them in the main server (superseding ADR 0053's separate-Lambda hint in
  practice), which implicitly creates an exception to ADR 0051's "no visitor reaches CMS code" rule.
- Password reset mail runs in `go h.sendResetLinks(...)` after response (`internal/admin/reset.go:74`,
  bead `umlaut-02c`) and can be frozen before completion on Lambda. Template has no `VpcConfig` (so
  Lambda has internet egress without NAT Gateway by default; VPC attachment for private SMTP would
  introduce NAT hourly cost). SES API over HTTPS 443 avoids SMTP credentials and port restrictions.
- Tracking: Proposed ADR 0072, bead `umlaut-ic8.5` and existing `umlaut-02c`.

### 7. Browser tests are small, stale in assumptions and not in CI

- `e2e/` has ~265 lines of Playwright specs (~15 tests), Chromium desktop only, in-memory store and
  admin credentials only. Not in `Taskfile` and not in CI. `umlaut-tdt.35` ("Browser tests for
  editorial flows") is closed while `parity.md:182` is unchecked.
- `e2e/tests/articles.spec.js` asserts a list has no text search and `palette.spec.js` comments that
  palette does not search text, although v0.39.0 / ADR 0063 added title search in lists, pickers and
  palette (e.g. `internal/admin/palette.go:39`).
- `roadmap.md` itself noted "Tests alone missed every item of stage 1" and relied on manual browser
  walk-throughs. Conclusion: convert the repeated walk-throughs into automated Playwright CI cases
  on SQLite (editor role, published record with sections, two-editor conflicts, approval,
  translations, 390 px viewport), rather than relying on manual checks alone.
- Tracking: bead `umlaut-15p`.

### 8. Structural coverage and fuzzing gaps (smaller)

- `internal/architecture/layers.go` enforces import rules only for `ui`, `content`, `identity`,
  `schema`, `store` and `admin`. Newer packages (`forms`, `media`, `snapshot`, `richtext`, `embed`,
  `oidc`, `smtpmail`) are not covered. Notably `internal/forms/handler.go` imports `identity`,
  `webauth` and `smtpmail`, so `forms` is an application/delivery boundary rather than pure domain.
  Tracking: bead `umlaut-92u`.
- No `Fuzz*` tests exist (`parity.md:183` unchecked). Tracking: bead `umlaut-5f0`.
- `test:shuffle` exists in `Taskfile.yml` but is not in `task check` (`parity.md:180` accurate).

### 9. Documentation, metrics and Git/beads hygiene (fixed or queued on 2026-12-28)

Found during review:
- `roadmap.md` listed already-shipped v0.36–v0.49 work as "Stage 2 (now)" and Stage 3 next steps
  (including approval shipped in v0.49.0), and put AWS at Stage 4 while beads said Stage 2/3.
- `parity.md` header and `editorial-surface.md` said tables, video/map embeds and forms were "Not
  planned" while later rows marked them `[x]` and CHANGELOG shipped them. `parity.md` had not been
  touched since v0.49 (`5eedcc0`).
- `scripts/roadmap.sh` had a hardcoded `stage_of` mapping sections to legacy phases 1–6 unrelated to
  roadmap stages, and generated `stage:` front matter plus a `Stage` column on the public status page.
- Gitflow: tags sit on `main` merge commits (`Merge branch 'develop': v0.51.0` = `2b2aec7`), and those
  merges were never merged back into `develop`. `develop` was 61 commits behind `main` (all release
  merge commits) with 0 unique commits, so `git describe --tags` on `develop` printed
  `v0.8.0-406-g0953b76` and built binaries reported `v0.8.0` (`umlaut-2tx`, still open in git).
- `AGENTS.md` said "No remote is configured yet", while remote `origin` existed and beads notes
  recorded pushes to `origin/develop`.

Actions taken in branch `docs/aws-first-review` on 2026-12-28:
- Updated `roadmap.md`, `parity.md`, `editorial-surface.md`, `overview.md`, `README.md`,
  `scripts/roadmap.sh`, `site/content/roadmap/_index.md` and `site/layouts/index.html`.
- Added Proposed ADRs 0069–0072 and index rows; none of their implementation tasks is claimable
  before owner acceptance (`umlaut-6ow`).
- In `bd`: created milestone epic `umlaut-ic8`, owner decision beads `umlaut-6ow` and `umlaut-ic8.1`,
  implementation/CI/API gaps beads listed above; moved stale `in_progress` `umlaut-a6m` and
  `umlaut-jw8` back to `open` blocked on `umlaut-ic8.1`; raised `umlaut-ap5` and `umlaut-3ip` to P1;
  deferred conditional/unplanned items (`tdt.18`, `tdt.29`, `tdt.30`, `tdt.31`, `y57.12`, `y57.13`);
  lowered legacy container epics (`tdt`, `qah`, `1ro` to P2; `8xo`, `y57` to P3); cleaned bogus
  dependencies (`y57.7` GraphQL blocking palette `tdt.33`, grab-bag `y57.9` blocking scheduling/webhooks);
  narrowed or annotated partially shipped open tasks (`tdt.21`, `tdt.32`, `tdt.33`, `y57.9`, `qah.10`)
  without auto-closing unverified work; stored `bd remember` keys `direction-aws-first` and
  `quality-gates-scope`.
