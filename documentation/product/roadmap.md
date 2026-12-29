# Roadmap: what to build next

This file is the single source for **order of work**. Live task status lives in beads (`bd ready`,
`bd show <id>`); the feature inventory lives in [parity.md](parity.md) and feeds the public status
pages. ADRs in `documentation/adr/` explain why a decision was made.

Beads must reference named goals or epic IDs (such as `umlaut-ic8`), **not** hardcoded "Stage N"
numbers — stage numbering in old bead notes went stale three times. If a bead's prose disagrees with
code or this file, check `CHANGELOG.md` and the code, then fix the bead before working on it.

## Goal

A marketing administrator or editor does their daily work without a developer. The measure: an editor
finds content, changes it without risk to anyone's work, and publishes it together with others, for
sites whose public visitors are served static files.

The strategic direction is **AWS-first serverless** (ADR 0051): public visitors get only static
objects from S3 + CloudFront (no Lambda and no database on the visitor path), one installation per
customer AWS account, serverless editor plane with DynamoDB and S3, declared access patterns instead
of arbitrary filtering (ADR 0052), and trimmed scope with no `bbolt` cache (ADR 0053). **Full parity
with the reference CMS is not a goal.**

The dated evidence behind the current order is the 2026-12-28 review:
[../research/0002-architecture-and-roadmap-review-2026-12-28.md](../research/0002-architecture-and-roadmap-review-2026-12-28.md).

## Already delivered (do not rebuild from old beads)

- **Page building (v0.31–v0.35, ADR 0060–0061):** labels and written field order in blocks/groups,
  images/files/relations inside blocks and groups, add-by-type, fold, duplicate and reorder sections,
  ordered reference lists, field-level errors, hidden fields in groups/blocks, single groups, editor
  tabs (`tab`) and named collapsible sections (v0.48, ADR 0066). Page-building epic `umlaut-4hp` is
  complete.
- **Editor field and rich-text gaps (v0.36–v0.48):**
  - conflict-safe save in the panel (`umlaut-0va`, v0.36.1) and revision pins on Publish/Unpublish, Discard and Restore;
  - tables in rich text, `table` field (v0.37, v0.40, ADR 0062);
  - finding records by any part of title in lists, pickers and palette (v0.39, ADR 0063);
  - field `default`, number `min`/`max` (v0.41), select option labels and selection limit (v0.42),
    image/file `accept` and count limits (v0.43);
  - video embeds in rich text (v0.38), map embeds (v0.46), `video` field (v0.47, ADR 0065);
  - history names who saved each version (v0.44) and recent changes on the dashboard (v0.45);
  - integer, e-mail, URL and multiple-select fields, slug generation, editorial surface items from
    ADR 0055 waves 1–2 (translations written in API and panel, inline upload, consumer preview,
    revision compare, where-used, password reset, forms first slice ADR 0059).
- **Approval before publication (v0.49, ADR 0067, `umlaut-tdt.19`):** `workflow: approval`, `approve`
  permission, someone else approves before publish, dashboard queue. Delivered ahead of the old
  roadmap's Stage 3.
- **Panel polish (v0.50–v0.51):** collapsible publishing column, block move controls in folded headers,
  API JSON view, sidebar grouping and collection icons (ADR 0068), account page separated from user
  list, Schema page, mobile menu, Tiptap dialogs for links/videos/maps.

## Order of work now

### Immediate — Integrity, contract alignment and CI gates (start here; no owner ADR or AWS account needed)

Take in order, one item per branch from `develop`.

1. **Smaller ready items (P2/P3, between larger items):** `umlaut-w2f` (public slug lookup route per
   ADR 0038, or amend ADR 0038 first; P2), `umlaut-92u` (extend architecture import rules to remaining
   packages; P2), `umlaut-9bj` (ADR/owner decision on REST hard `DELETE` vs panel Trash and missing REST
   trash endpoints; P2 — site docs already warn `DELETE` is permanent), `umlaut-qf1` (optional structured
   error paths for nested block fields; P3), `umlaut-5f0` (fuzz parsers; P3). `umlaut-po2` (real IdP OIDC
   test) needs a real IdP and fits naturally in the AWS-first milestone. Legacy residuals `tdt.21`,
   `tdt.32`, `tdt.33` are narrowed in beads to verification/confirmation of already-built features —
   confirm with owner and close or finish their small remaining criterion, do not rebuild them.


### Editor priorities — Change webhooks and scheduled publication (Accepted ADRs 0074 and 0073)

Owner decision on 2026-12-28: **both are real requirements, not "maybe someday" items.** Both ADRs are now
**Accepted** (`umlaut-8xt` closed by owner direction) and **implemented and merged to `develop` and `main`**:

1. **Change-notification webhooks — ADR 0074 (`umlaut-tdt.29` closed; landed on `develop`/`main`):**
   built in full: `--webhooks` / `UMLAUT_WEBHOOKS_PATH` YAML config with `contracts/webhooks.schema.json`,
   HMAC `X-Umlaut-Signature` + `X-Umlaut-Delivery` and monotonic `version`, public-transition events only
   (`record.published`, `record.unpublished`, `record.removed`), synchronous SQS `SendMessage` handoff
   before HTTP return on Lambda and separate non-LWA `WorkerFunction` (`worker` binary) with DLQ, bounded
   in-process worker pool locally, and redacted last-100 history at `/admin/webhooks` (`users.manage`).
   Reference: `documentation/reference/webhooks.md`.
2. **Scheduled publication and expiry — ADR 0073 (`umlaut-tdt.18` closed; landed on `develop`/`main`):**
   built in full: pinned draft revision + `schedule_version` on `Record` and revisions, atomic due index
   (`schedules` table in SQLite, `<prefix>_schedules` table in DynamoDB) updated in the same repository
   transaction (no `Scan`, no per-collection GSI), repository CAS on `schedule_version` so overlapping
   workers apply once, pinned content published into `live` while newer draft `data` stays draft, expiry
   wins after downtime, publish-now/unpublish/trash cancel deadlines, approval re-checked at run time with
   `Failure` recorded for review on domain refusal and deadline retained on transient storage errors.
   Shared post-commit snapshot delta and webhook seam (no webhook on schedule-only edits). OpenAPI
   `PUT`/`DELETE /api/v1/{type}/{id}/schedule`, panel Schedule page (UTC inputs, failure alert), EventBridge
   `rate(1 minute)` rule to `WorkerFunction` on AWS, 5 s ticker + start-up pass locally, and non-HTTP CLI
   `umlaut worker schedules`. Reference: `documentation/reference/scheduled-publication.md`.

### Public-plane architecture — Structural fixes for S3 snapshot and AWS runtime (ADRs 0069–0072 all landed on `develop` and `main`)

**Shipped from this section (owner-accepted 2026-12-28):**
- **ADR 0075 — Snapshot delivery contract and rich-text HTML map (`umlaut-8wq`, `umlaut-hra`):**
  `contracts/snapshot/` JSON Schemas and golden fixtures verified against real publisher output,
  `snapshot_version: 1` in `manifest.json`, and the optional `html` map of rich-text field paths to
  `richtext.RenderHTML` output alongside unchanged `data` (`documentation/reference/snapshot.md`).
- **ADR 0070 — Incremental snapshot synchronisation (`umlaut-ic8.3`):** publish/unpublish/trash/delete
  write per-record deltas to S3/disk **outside** the content write lock, update `<type>/index.json` and
  `manifest.json` with ETag compare-and-swap (no bucket listing), store dirty markers in the same
  repository transaction, and report `public_copy_pending: true` with HTTP 200 instead of post-commit
  `ErrPublicCopy` errors. Backlog drains on later publishes,
  on every scheduled run (`ReconcilePublic`) and on `SyncPublic`.

**All three were accepted by the owner on 2026-12-28 (`umlaut-6ow` closed).** They are implemented in
contract-first branches in the order ADR 0069 (public media) → ADR 0071 (schema gate + CLI) → ADR 0072
(Lambda edge/secrets/OIDC/forms/SES). Their headers become `Accepted` in each branch's contract commit.

Boundary rule (owner decision 2026-12-28): **external frameworks (Astro, Hugo, Eleventy…) own consumer
HTML templates, CSS, routing and builds.** umlaut owns the published data/media delivery contract and
does not build consumer themes or page renderers.

- **ADR 0069 — Public media on the static snapshot plane (`umlaut-ic8.2` closed, landed on `develop`/`main`):** published media preset WebP variants and originals materialised into
  the public snapshot sink under versioned `media/<id>/<version>/...` keys; optional `assets` map on
  snapshot JSON (contract in `contracts/snapshot/record.schema.json` + golden) and public URLs in rich-text
  `html` via `richtext.WithMediaURL`; only published media resolved, unpublished never public; versioned
  cleanup on full `media` reconcile; `SnapshotPublicUrl` parameter / `UMLAUT_SNAPSHOT_PUBLIC_URL`.
- **ADR 0071 — DynamoDB schema gate and explicit provisioning (`umlaut-ic8.4` closed, landed on `develop`/`main`):** shared `gateModel` over `AppliedModel`/`SaveAppliedModel` on both SQLite and
  DynamoDB (baseline item `pk="schema", sk="applied_model"` in `<prefix>_identity`), saved after server
  assembly, with `--accept-schema-change` and `UMLAUT_ACCEPT_SCHEMA_CHANGE` override. Non-HTTP CLI
  `umlaut schema apply` (`EnsureSchema`: missing tables, sequential GSI `UpdateTable` with ACTIVE waits
  and `gk_`/`gs_` key backfill on existing records, gate before baseline save) and `umlaut schema reconcile`
  (`SyncPublic` + `ClaimExisting` under installation write lock). Runtime Lambda IAM has no table management
  permissions (tested); `deploy/README.md` uses CI/release provisioning instead of Ctrl-C.
- **ADR 0072 — Lambda edge, secrets, OIDC, forms boundary and mail (`umlaut-ic8.5` and `umlaut-02c` closed, landed on `develop`/`main`):** CloudFront distribution (`CachingDisabled` for panel/API,
  `AllViewer` origin request policy) in front of the Function URL with `X-Umlaut-Origin-Secret` header from
  generated Secrets Manager secret (verified constant-time in `behindFunctionURL` middleware; direct
  Function URL calls get 403 and header stripped on success). `WafWebACL` (Scope CLOUDFRONT) with
  `AWSManagedRulesCommonRuleSet` and IP rate-based Block rule on POST login/auth/forms. Fixed WAF monthly
  cost and us-east-1 WAF placement documented in stack Description and `deploy/README.md`; `AdminUrl`
  output points at CloudFront. Secrets (`AdminPassword`, `AdminToken`, `SmtpUrl`, `TotpKey`, `PreviewSecret`,
  `OidcClientSecret`) via Secrets Manager resources + `Fn::If` dynamic references; all 6 `UMLAUT_OIDC_*`
  env entries. Public forms opt-in on Lambda via `EnablePublicForms` + `FormsOrigins` (unmounted otherwise).
  SES v2 mailer `internal/sesmail` (new `service/sesv2` module, IAM `ses:SendEmail`/`ses:SendRawEmail` scoped to
  `identity/*` ARNs) selected via `UMLAUT_SES_REGION` (+ `UMLAUT_SMTP_FROM`). Password reset mail now sent
  synchronously before response with bounded context and 500 ms minimum timing floor (closes `umlaut-02c`);
  form mail also bounded-timeout before response. IAM table-management actions verified absent in runtime
  roles and non-existent `dynamodb:TransactWriteItems` IAM action removed (verified against AWS IAM docs).
  Templates pass `cfn-lint` with pinned `1.64.0` (added to CI `check` job). Real AWS account verification
  (`umlaut-a6m`, `umlaut-jw8`, `umlaut-34n`) still requires owner AWS account + budget consent (`umlaut-ic8.1`).

All four waves from this section (ADRs 0069, 0071, 0072 and the schema gate work) are now merged on
`develop` and `main`. Remaining before calling the milestone complete on AWS is first-account deployment
verification, which requires owner AWS account and budget consent (`umlaut-ic8.1`).
Each starts contract/ADR alignment first and is tested against LocalStack (CI `localstack` job).

### Milestone `umlaut-ic8` — First real static site on AWS end to end

**Fix before the first deployment:** `umlaut-3q3` — the editor CloudFront distribution forwards the viewer's
`Host` header, which a Function URL origin does not expect (deferred by the owner on 2026-12-29).

**Requires owner input first:** `umlaut-ic8.1` (AWS account, region, budget ceiling and explicit cost
consent). Until then `umlaut-a6m` (deploy Lambda stack), `umlaut-jw8` (CloudFront/S3 snapshot) and
`umlaut-34n` (DynamoDB measurement) stay open and **blocked** on `umlaut-ic8.1` — none is being actively
worked on and none should be claimed by an agent without an account.

Milestone `umlaut-ic8` is done only when all of these hold on real AWS:

1. CloudFormation stacks deploy cleanly with the ADR 0071 provisioning step (no developer laptop
   running `serve` against cloud tables) and ADR 0072 ingress/secrets/OIDC settings. Close `umlaut-a6m`.
2. A realistic consumer site (`umlaut-8wq` output or a real Hugo site) renders a page built in the
   panel with sections/blocks, an image from the library, rich text with an image, a relation, a
   locale translation and **navigation menus** (`umlaut-1ro.11`, which gets its own ADR before code —
   menus belong to site structure and land naturally here). Static HTML is published and served from
   the public CloudFront distribution (`umlaut-jw8` closed).
3. A user with the `editor` role (not only admin) edits a published page, requests approval, and a
   second user approves and publishes it; visitors see the new HTML and images within the documented
   cache window. Also verify a scheduled publication fires
   within its one-minute window, emits the configured change webhook to an external receiver (and
   plain draft saves do not), and an external builder/callback rebuilds from the signal. Verify measured
   publish/sync latency at estate scale.
4. **Public-plane proof:** browser and CloudFront/S3 request metrics show public page and image loads
   cause **zero editor Lambda invocations and zero DynamoDB reads**. Measure DynamoDB RCU/WCU on editor
   operations (`umlaut-34n` closed) and record whether ADR 0052/0053 cost assumptions hold before
   considering any cache (never `bbolt`).
5. OIDC login verified against a real IdP (`umlaut-po2`), local break-glass still works, password reset
   mail actually arrives on Lambda (`umlaut-02c` closed), and a backup/restore path for DynamoDB and
   media bucket is tested and documented (`deploy/README.md` and `documentation/reference/`).

### After milestone `umlaut-ic8` — only against concrete model or customer needs

These stay out of the active queue until a real content model or customer requirement asks for them:

- Field rules from `umlaut-qah` residuals: date precision/`not_before`/timezone (`qah.7`, P3), model
  `read_only` (`qah.8`, P3). Low priority unless a model fails without them.
- `json` field type (`qah.10`, P3 — scoped to an ADR for `json` only). **`location`/geocoding stays out**
  per ADR 0053 and ADR 0062 unless a concrete customer case justifies a new ADR.
- Reusable content components (`umlaut-qah.17`) and schema split across files (`parity.md`) — do when
  real projects show repeated YAML duplication, not before.
- Media library folders (`qah.15` ADR, `qah.6` follow-up), pictures in table cells (`qah.14`), table
  display for repeatable groups (`qah.18`) — optional polish.
- Record-level scope per action and collection-level permission model (`umlaut-8wp`, needs ADR).
- Webhook on a **form submission** (`umlaut-8xo.4`, open P3, distinct from content-change webhooks above):
  waits for a concrete receiver (CRM/chat) and follows ADR 0059 / ADR 0035 signing rules.

## Not planned / out of scope

GraphQL (`/graphql`, ADR 0034 superseded in part), full-text search over records/translations (ADR 0036
superseded in part), arbitrary record `filter`/`sort` beyond declared access patterns (ADR 0052),
PostgreSQL and MariaDB storage backends, legacy public HTML routes `/{type}/{id}`, complex lease-fenced
data migrators, full-store `verify` suites, embedded `bbolt` caching (ADR 0053), MCP server and AI
assistant (`tdt.31`, `y57.13`, `tdt.30`, `y57.12` deferred — require a new Accepted ADR). Also out of
scope: umlaut itself rendering and hosting public HTML pages as a CMS server (it is headless; the public
plane serves static files built from the snapshot, ADR 0051).

## How to work on an item

1. Run `bd ready` (prefer concrete tasks over container epics), read `bd show <id>` including notes and
   dependencies, and check `CHANGELOG.md`/code so you are not rebuilding a shipped feature. Claim one
   item at a time (`bd update <id> --claim`) on its own branch from `develop`.
2. A structural change needs an **Accepted** ADR (Proposed ADRs above are not enough). A contract change
   to `contracts/` goes in its own commit before the code. A new runtime dependency is justified in its
   ADR.
3. Write the failing test first (behaviour-named `Test<Subject>_<Behaviour>`). `task check` must pass.
   `task check` covers memory/SQLite while CI also runs a separate `localstack` job for DynamoDB/S3. Its
   `playwright` job runs the browser tests. `task check` runs neither: run them explicitly for storage or
   admin/UI changes and state plainly what you did and did not run.
4. For anything an editor sees, check it in a browser as the real role (including `editor`, not only
   admin), at desktop width and at 390 px, on a model with sections, on a new record and on an already
   published record. Automated Playwright coverage is part of that; manual walk-through
   is a supplement, not the only safety net. On a phone check viewport screenshots of the live screen —
   a full-page screenshot draws fixed bars in the middle of the page.
5. **Keep status sources in sync in the same change:** when a feature ships or scope changes, update
   `documentation/product/parity.md` (and any affected row in `overview.md`), run `task docs:roadmap`
   so `site/content/roadmap/` and `site/data/progress.yaml` regenerate, and update/close the matching
   bead with what was verified. Never leave `parity.md` untouched for a whole release.
6. Report what was checked and what was not. Commit, merge to `main`, release or push only after the
   owner agrees. Do not run `bd dolt push` without explicit permission.
