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
  - conflict-safe save in the panel (`umlaut-0va`, v0.36.1 — residual Publish/Discard/Restore pinning
    remains in `umlaut-ap5`);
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

Take in order, one item per branch from `develop`. Items 1–5 are the current priority queue.

1. **`umlaut-ap5` (P1 bug)** — pin expected draft revision on panel Publish, Discard and Restore
   (save is already pinned). Test first. Pair with `umlaut-15p` browser test so both users are covered.
2. **`umlaut-3ip` (P1 bug)** — make slug-claim writes + record update one DynamoDB transaction instead
   of write-then-best-effort-rollback, and close or explicitly ADR-scope ADR 0039 locale/trash scopes.
   Run shared contract tests locally against LocalStack (`task dev:up`, `task dev:test-dynamo`).
3. **`umlaut-8qe` (P1 bug, found in docs audit 2026-12-28)** — a stale `If-Match` write gets HTTP 412
   with problem `type: urn:umlaut:problem:internal-error` and `title: "Internal error"` because
   `kindByStatus` in `problem.go` lacks 412. Clients matching on `type` (as ADR 0023 instructs) cannot
   tell a concurrency conflict from a server crash. Test first, contract check, pick proper slug.
4. **`umlaut-in7` (P1 security bug, found in docs audit 2026-12-28)** — session cookies lack `Secure`
   when umlaut runs behind a TLS-terminating reverse proxy on plain HTTP (`Secure: r.TLS != nil` in
   `webauth.go`). Test first, honour trusted proxy proto or explicit https public URL config.
5. **`umlaut-32q` (P1 bug / contract divergence)** — ADR 0040 (Accepted) promises JSON Merge Patch and
   no full replacement, but REST only has full-replacement `PUT`. Either specify and implement partial
   updates contract-first in `contracts/openapi.yaml` (own commit before code), or write a short ADR
   amending ADR 0040 and have the owner accept it. Also settle `Location` on create (docs omitted it;
   code returns `ETag` and JSON only). Do not leave an Accepted ADR contradicting code.
6. **`umlaut-86v` (P1 task)** — run DynamoDB (content, identity, forms, lock/rate-limit) and S3/snapshot
   suites against LocalStack in GitHub Actions. Today they skip silently in `task check` and CI.
7. **`umlaut-15p` (P1 task)** — run Playwright in CI against SQLite (`--db`), replace stale
   "no text search" assertions with ADR 0063 behaviour, and cover the five core risk scenarios (two
   editors conflict, editor-role page building on published record, approval flow, translations,
   390 px viewport).
8. **`umlaut-2tx` (P3 git hygiene)** — merge `main` back into `develop` once the owner approves git
   mutations, so release tags are ancestors of `develop` and `git describe` on `develop` stops
   reporting `v0.8.0`. Release flow rule is in `AGENTS.md`.
9. **Smaller ready items (P2/P3, between larger items):** `umlaut-w2f` (public slug lookup route per
   ADR 0038, or amend ADR 0038 first; P2), `umlaut-92u` (extend architecture import rules to remaining
   packages; P2), `umlaut-9bj` (ADR/owner decision on REST hard `DELETE` vs panel Trash and missing REST
   trash endpoints; P2 — site docs already warn `DELETE` is permanent), `umlaut-qf1` (optional structured
   error paths for nested block fields; P3), `umlaut-5f0` (fuzz parsers; P3). `umlaut-po2` (real IdP OIDC
   test) needs a real IdP and fits naturally in the AWS-first milestone. Legacy residuals `tdt.21`,
   `tdt.32`, `tdt.33` are narrowed in beads to verification/confirmation of already-built features —
   confirm with owner and close or finish their small remaining criterion, do not rebuild them.

### Editor priorities — Change webhooks and scheduled publication (need Accepted ADRs 0074 and 0073)

Owner decision on 2026-12-28: **both are real requirements, not "maybe someday" items.** Receivers outside
umlaut's own S3 bucket must be notified when published content changes, and editors frequently need to
write an entry now and have it published at a specific time. Both tasks were moved out of `deferred` back
to **`open` (P1)** and sit in `bd ready` **only after** the owner accepts their Proposed ADRs — they are
blocked by owner decision gate **`umlaut-8xt`**. Neither task requires a real AWS account to implement and
test locally (LocalStack SQS and local worker/SQLite paths suffice for development and CI).

Recommended order between the two: build the **public-change event seam together with change webhooks
first (`umlaut-tdt.29`, ADR 0074)**, then scheduled publication (`umlaut-tdt.18`, ADR 0073) — because a
scheduled publish must go through the exact same post-commit public-change path (snapshot update +
webhook notification) as a manual publish, and reusing one hook avoids diverging behaviour.

1. **`umlaut-tdt.29` (P1) — Change-notification webhooks (Proposed ADR 0074, supplements ADR 0035):**
   notifies configured receivers that published content changed so they can pull fresh state.
   - Endpoints and secrets in configuration, **not** a settings page in the panel (ADR 0035 explicitly
     rejected panel-managed webhooks).
   - Emits only when public `live` state changes: `record.published` (manual or scheduled publish),
     `record.unpublished` (explicit unpublish or expiry) and `record.removed` (trash/delete of a published
     record). **Never** on plain draft saves, draft restores or schedule-only edits — receivers of static
     builds must not rebuild on every autosave.
   - Small HMAC-signed JSON signal (`event`, `type`, `id`, `version`, `at`) with delivery ID for
     deduplication; secrets, bodies and URLs never written to logs or history.
   - Durable handoff **before** the Lambda handler returns (SQS `SendMessage` on AWS outside the write
     lock, then a consumer with short timeout, bounded retries and DLQ; bounded worker on local
     SQLite/memory) — zero post-response goroutines that Lambda freeze could drop. Read-only last-100
     delivery history with URL/secret redaction per ADR 0035.
   - Requires adding `aws-sdk-go-v2/service/sqs` (justified in ADR 0074); LocalStack already runs SQS.
2. **`umlaut-tdt.18` (P1) — Scheduled publication and expiry (Proposed ADR 0073, amends execution of ADR 0046):**
   editor sets `publish_at` (UTC) and optional `expire_at` on a record to publish at a chosen time.
   - Keeps ADR 0046 domain guarantees: schedule pins the reviewed draft revision and `schedule_version`
     (later draft edits do not change what goes out); publish-now/unpublish cancel deadlines;
     change/cancel checks version; `expiry` wins when both deadlines pass during downtime; UTC times in
     revisions and audit.
   - **Execution on AWS (amends ADR 0046's 5 s in-process loop):** one CloudFormation-managed EventBridge
     Scheduler cron (`rate(1 minute)`) invokes a stateless worker entry point that queries one schedule
     index partition/table by `due_at <= now` (`Query`, never `Scan`) — no per-record `CreateSchedule`
     calls and no `iam:PassRole`. UI/API docs state scheduled publication on AWS happens **within one
     minute** of the chosen time; local SQLite `serve` keeps a 5 s in-process ticker with clean shutdown.
   - **Pinned revision publication, not current-draft `Publish`:** a dedicated domain method under the
     write lock updates `live`/`LiveTranslations` from the pinned revision while leaving newer draft
     edits in `data` unpublished, atomically advancing `schedule_version` so two overlapping worker runs
     cannot publish twice. Processes due items in small batches so lock is not held across backlogs.
   - **Approval interaction (ADR 0067):** only publication-eligible content can be scheduled on
     `workflow: approval` types and approval is re-checked at run time, so scheduling cannot bypass review.
   - Runs through the same post-commit snapshot update and public-change webhook hook as manual publish.

### Public-plane architecture — Structural fixes for S3 snapshot and AWS runtime (need Accepted ADRs 0069–0072)

**Blocked until the owner accepts or amends Proposed ADRs 0069–0072 (decision bead `umlaut-6ow`) and
ADR 0075 (separate decision bead `umlaut-hra`).** Implementation beads have `blocked-by` dependencies
on those gates so `bd ready` hides them until the ADR status in `documentation/adr/` and
`documentation/adr/README.md` is `Accepted`. A `Proposed` ADR is a proposal to discuss, never permission
to write implementation code.

Boundary rule (owner decision 2026-12-28): **external frameworks (Astro, Hugo, Eleventy…) own consumer
HTML templates, CSS, routing and builds.** umlaut owns the published data/media delivery contract and
does not build consumer themes or page renderers.

1. **ADR 0070 — Incremental snapshot synchronisation (`umlaut-ic8.3`):** stop rewriting every record
   of a type in S3 on every publish, and move S3 I/O out of the global write lock (which is a 60 s
   non-renewed lease on DynamoDB under a 30 s Lambda timeout). Adds dirty tracking and reconciliation
   instead of misleading post-commit `ErrPublicCopy` errors.
2. **ADR 0069 — Public media on the static snapshot plane (`umlaut-ic8.2`):** publish referenced media
   variants into public S3 + CloudFront and put resolved public asset URLs in snapshot output, so
   public visitors never hit Lambda `/media/...` and media URLs work on a static host.
3. **ADR 0071 — DynamoDB schema gate and explicit provisioning (`umlaut-ic8.4`):** ADR 0010 schema gate
   on DynamoDB (today SQLite-only despite `--accept-schema-change`), plus non-HTTP CLI `schema apply` /
   `schema reconcile` for tables/GSIs, slug claims and public copy — replacing "run a local server
   against cloud DynamoDB and Ctrl-C" and Lambda `--skip-startup-sync` drift.
4. **ADR 0072 — Lambda edge, secrets, OIDC, forms boundary and mail (`umlaut-ic8.5`, plus `umlaut-02c`):**
   WAF on CloudFront/API Gateway in front of Function URL (noting WAF's fixed monthly cost), origin
   verification so raw Function URL cannot bypass WAF, Secrets Manager, `UMLAUT_OIDC_*` env in template,
   explicit public-forms topology (amends ADR 0051 for forms POSTs only), SES API mail transport and
   removal of post-response reset-mail goroutine (`umlaut-02c`).
5. **ADR 0075 — Snapshot delivery contract and rich-text HTML map (`umlaut-8wq`, separate gate `umlaut-hra`
   so it can be accepted independently of ADRs 0069–0072):** JSON Schemas and golden example fixtures in
   `contracts/snapshot/` asserted against real publisher output, `snapshot_version: 1` in `manifest.json`,
   and a parallel `html` map on snapshot record objects mapping rich-text field paths to safe
   `richtext.RenderHTML` output (`data` unchanged). Gives external SSGs both zero-walker HTML for rich text
   and structured JSON/blocks for their own components. Coordinate `<img>` URLs with ADR 0069 so rendered
   HTML uses public static media URLs once 0069 lands.

Recommended implementation order after acceptance: `umlaut-ic8.3` and `umlaut-ic8.2` first (public
plane correctness and publish scaling), `umlaut-ic8.4` alongside or right after (provisioning needed
for any real environment), then `umlaut-ic8.5`. Each starts contract/ADR alignment first and is tested
against LocalStack (`umlaut-86v` makes that a CI gate).

### Milestone `umlaut-ic8` — First real static site on AWS end to end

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
   cache window. If ADRs 0073 and 0074 are accepted by then, also verify a scheduled publication fires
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
   `task check` does **not** yet cover LocalStack DynamoDB/S3 tests or Playwright e2e (until `umlaut-86v`
   and `umlaut-15p` land): run the relevant suites explicitly for those areas and state plainly what
   you did and did not run.
4. For anything an editor sees, check it in a browser as the real role (including `editor`, not only
   admin), at desktop width and at 390 px, on a model with sections, on a new record and on an already
   published record. Automated Playwright coverage is part of that (Immediate section, item 5); manual walk-through
   is a supplement, not the only safety net. On a phone check viewport screenshots of the live screen —
   a full-page screenshot draws fixed bars in the middle of the page.
5. **Keep status sources in sync in the same change:** when a feature ships or scope changes, update
   `documentation/product/parity.md` (and any affected row in `overview.md`), run `task docs:roadmap`
   so `site/content/roadmap/` and `site/data/progress.yaml` regenerate, and update/close the matching
   bead with what was verified. Never leave `parity.md` untouched for a whole release.
6. Report what was checked and what was not. Commit, merge to `main`, release or push only after the
   owner agrees. Do not run `bd dolt push` without explicit permission.
