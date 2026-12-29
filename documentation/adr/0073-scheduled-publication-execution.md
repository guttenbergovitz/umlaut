# ADR 0073: Scheduled publication and expiry execution

- **Status:** Accepted
- **Date:** 2026-12-28

This proposal keeps ADR 0046's domain rules for pinned scheduled publication and expiry and replaces
its runtime trigger on serverless. It takes effect only when the owner changes the status to
`Accepted` (owner gate `umlaut-8xt`; implementation task `umlaut-tdt.18`). The owner confirmed on
2026-12-28 that scheduling an entry written now to publish at a chosen time is a frequent editor
request. When accepted, mark ADR 0046 as `Superseded in part by 0073` in its header and in
`documentation/adr/README.md` (execution mechanism and polling interval only; the rest of ADR 0046
stands).

## Context

ADR 0046 (Accepted) made an important editorial rule: a schedule pins the exact reviewed draft
revision and a `schedule_version` so later draft edits never change what goes live. It also decided
that publish-now/unpublish cancel deadlines, changing/cancelling checks the version the editor saw,
`expiry` wins when both deadlines pass during downtime, times are UTC, and schedule fields appear in
revisions and audit. Its execution rule was: the server checks due work at startup and every 5 seconds.

That execution rule fails on the AWS target runtime (ADR 0051):

- Lambda execution environments are frozen between invocations, so an in-process ticker does not
  run reliably; multiple concurrent Lambda instances would each run their own 5 s loop.
- A long-running `serve` poller doing full-table scans per tick would violate ADR 0052 (declared
  access patterns, no `Scan`) and could hold the installation-wide write lock while applying a large
  backlog of due items.
- Records live in per-type tables (`dynamostore.Store` uses `s.table(typ)`). Adding a `due_at` GSI to
  every content table just to poll deadlines means new indexes on every collection table and a
  cross-type query cannot run as one `Query`.

The current domain method `Service.Publish` (`internal/content/service.go:297`) publishes the
*current* `rec.Data` into `rec.Live` and checks `s.approved(rec)` on the current draft. Scheduled
publication of a pinned revision is different: if an editor scheduled revision 10 and then saved
revision 11, at the scheduled time revision 10 must become the public `live` copy while revision 11
stays an unpublished draft in `rec.Data` — `Publish` as written would publish revision 11 instead.

## Options considered

### Trigger mechanism on AWS

#### Option A: One recurring EventBridge Scheduler cron (every minute) invoking a stateless worker Lambda

A single CloudFormation-managed schedule (`rate(1 minute)` or `cron`) invokes a due-work function
(entry point of the same binary). The function queries one schedule index for items with `due_at <= now`,
processes a bounded batch, applies each schedule atomically and exits.

- Benefits:
  - No per-record `CreateSchedule`/`DeleteSchedule` calls on save and no `iam:PassRole` for user-set
    schedules — changing a schedule in the editor is a normal record write, not an IAM/AWS API
    lifecycle call.
  - Self-healing: if the function or AWS was down at 09:00, overdue items still match `due_at <= now`
    and ADR 0046's expiry-wins rule is applied deterministically.
  - Fits ADR 0053's rule ("external schedule rather than a background loop in the editor process")
    without managing per-item cloud resources. One invocation per minute is ~43k/month (within
    Lambda's free monthly request allowance; DynamoDB reads via one `Query` are negligible).
- Costs and risks: deadline precision is up to ~1 minute (plus batch processing), not ADR 0046's ≤5 s.
  Editors must be told "runs within one minute of the chosen time". Backlogs are processed in bounded
  batches so one worker never runs past Lambda timeout.

#### Option B: One EventBridge Scheduler schedule per content record (`CreateSchedule`/`DeleteSchedule`)

The editor API creates, updates and deletes an AWS Schedule per record (or per deadline) targeting the
worker Lambda.

- Benefits: fires at the exact minute set by the editor rather than within a cron tick.
- Costs and risks: editor write paths now perform external AWS Scheduler API calls (and retries,
  compensating deletes on failures); needs `scheduler:*` and `iam:PassRole` on the runtime Lambda role
  (PassRole expands blast radius of the editor Lambda); orphan schedules must be garbage-collected;
  downtime-missed schedules still need explicit catch-up logic.

#### Option C: Keep ADR 0046's 5 s loop in `serve` on Lambda

Rejected: frozen instances do not tick and concurrent instances duplicate work.

### Where the due-work index lives

- **Option D1: Dedicated schedule index items in one table/partition (recommended).** Store a schedule
  index item per record deadline (partition `pk = "schedule"`, sort key `due_at#type#id`, plus a `due_at`
  GSI if placed in a shared table) holding `typ`, `id`, `schedule_version` and the deadline kind.
  Written and deleted together with the record's schedule fields (same write-lock / transaction
  discipline as other record writes). One `Query` serves all types without touching content table
  indexes. Record fields on the record remain the user-facing/audited schedule values (ADR 0046).
- **Option D2: `due_at` GSI on each per-collection content table.** Doubles schedule index maintenance
  per collection, requires GSI provisioning for every collection table and still queries N tables
  per run. More moving parts than D1 for no benefit at editorial scale.

## Decision

Proposed:

1. **Domain semantics from ADR 0046 stand unchanged:** pinned draft revision, `schedule_version`,
   UTC times, Publish-now/Unpublish cancel both deadlines, version-checked change/cancel (`412`/`409`
   on stale version consistent with `If-Match` conventions in ADR 0040/0049), expiry wins when both
   passed while runtime was down, failure recorded for editor review when validation/references block
   publishing, transient storage errors retried on the next run, schedule fields in revisions and
   audit.
2. **Trigger execution (amends ADR 0046 for runtime):**
   - **On AWS / Lambda:** Option A — one CloudFormation EventBridge Scheduler cron (`rate(1 minute)`)
     invoking the binary's worker entry point (a non-HTTP run mode, e.g. `umlaut worker schedules` or
     Lambda event handler — concrete entry point specified before code so it does not conflict with
     the Lambda Web Adapter HTTP bootstrap). UI copy and API docs state that publication happens
     within one minute of the scheduled time on AWS. Local `serve` against SQLite (single process)
     keeps a simple in-process ticker checking due work every 5 seconds with graceful shutdown via
     `context` and `sync.WaitGroup` — no goroutine leaked past process exit.
   - **Due index:** Option D1 — a single schedule index partition/table with a declared `due_at`
     query (no `Scan`, ADR 0052). Index writes and record schedule fields update together under the
     content write lock (and in the same repository transaction where supported). Adding scheduling
     never requires a new GSI on every content collection table.
3. **Applying a pinned publication (new domain method, not `Publish`):** add a dedicated service
   operation (e.g. `PublishScheduled(ctx, typ, id, pinnedSeq, scheduleVersion)` or `ApplyDueSchedule`)
   executed **under the installation write lock with a conditional repository update on
   `schedule_version` and pending state**, so two overlapping worker invocations cannot apply the
   same schedule twice. It copies the pinned revision's data and translations into `live` /
   `LiveTranslations` and updates publish timestamps, but leaves a newer draft's `rec.Data` and
   `rec.Translations` untouched (those remain unpublished draft edits). An expiry applies the same
   unpublish transition as `Unpublish` (`Published=false`, `Live=nil`, `LiveTranslations=nil`).
4. **Approval interaction (ADR 0067):** scheduling records that a draft passed review at schedule
   time (or schedules an unapproved draft only to be refused at run time — choose explicitly: **only
   content eligible for publication per `Publishable` may be scheduled** on `workflow: approval`
   types, so an editor cannot bypass approval by scheduling it). At execution time, the pinned
   revision's approval eligibility is re-checked; if approval was invalidated or the content cannot
   pass validation/reference checks, the schedule fails and is recorded for review (ADR 0046 rule)
   rather than publishing unreviewed content. Exact `review` state transition of `rec.Data` (still
   draft) vs pinned published copy is defined in the implementation's failing tests before code.
5. **Batching and lock ownership:** the due-work worker claims/processes due items in small bounded
   batches and acquires the write lock per record (not across the whole backlog or any outbound HTTP
   delivery), so a backlog after a quiet weekend cannot starve editors for a minute.
6. **Downstream effects (shared public-change seam):** applying a scheduled publish or expiry goes
   through the same post-commit public-copy update and public-change notification seam as manual
   `Publish`/`Unpublish` (ADR 0070 for incremental snapshot sync; ADR 0074 for change-notification
   webhooks) — scheduled publication must update S3 public files and notify external receivers just
   like manual publication. Scheduling/rescheduling a draft itself does **not** change `live` and
   does **not** emit a public-change webhook.

## Consequences

- New Proposed ADR, implementation gated by owner decision bead `umlaut-8xt` and tracked by
  `umlaut-tdt.18` (P1, `open`, blocked by `umlaut-8xt`). If owner accepts, implementation starts with
  failing service/contract tests for: pinned older revision published while newer draft stays draft,
  expiry-wins after simulated downtime, double-worker execution applies once (idempotent
  `schedule_version`), version conflict on concurrent reschedule, approval refusal on unapproved
  pinned revision, and cancellation on publish-now/unpublish.
- Storage contract tests (`internal/content/contracttest`) gain schedule cases run on memory,
  SQLite and LocalStack DynamoDB; shared repository method updates schedule index item + record
  schedule fields atomically with the record update.
- `deploy/lambda.yaml` gains the EventBridge Scheduler rule and permission (no `iam:PassRole` needed
  for Option A) and `run.sh`/entrypoint gains the worker mode; `deploy/README.md` documents the
  1-minute granularity on AWS vs 5 s locally.
- `contracts/openapi.yaml` gains schedule fields/actions in its own commit before code (ADR 0002)
  and the editor UI shows scheduled state, pinned revision label and UTC/local input with clear UTC
  storage (browser walkthrough at desktop and 390 px per `AGENTS.md`).


## Implementation scope note (2026-12-28)

Accepted by the human owner on 2026-12-28 alongside ADR 0074 (`umlaut-8xt` closed). Implementation bead
`umlaut-tdt.18`; branch `feat/scheduled-publication` stacked on `feat/change-webhooks` (so scheduled runs
use the `ChangeNotifier` seam). Fixed decisions before code:

- **Record and revision storage:** `content.Schedule` struct
  `{PublishAt *time.Time, ExpireAt *time.Time, PinnedSeq int, Version int64, Failure string}` on
  `Record.Schedule *Schedule` (outside user `Data` fields so `checkData` never treats schedule fields as
  unknown model fields), and snapshotted on `content.Revision.Schedule`. Persisted in memory (deep-copied
  in `cloneRecord`), SQLite columns `records.schedule` and `revisions.schedule` (added with the existing
  `ALTER TABLE ADD COLUMN` migration helper) and DynamoDB `schedule` JSON-string attribute on record and
  revision items. In API JSON `schedule` appears on `Record` only when at least one deadline is pending or
  `Failure` is non-empty.
- **Due index (Option D1, no Scan):** maintained by the repositories from `rec.Schedule` in the **same
  repository transaction** as `Insert`/`Update` and removed on `Delete` (no separate caller API needed to
  keep index and record consistent):
  - *SQLite:* table `schedules (type, id, due_at TEXT, publish_at TEXT, expire_at TEXT, pinned_seq, version)`
    with `PRIMARY KEY (type, id)` and index on `due_at`, where `due_at` is the earliest non-null deadline as
    a fixed-width 19-digit UnixNano UTC string (lexicographic order = time order); `DueSchedules` is an
    indexed `WHERE due_at <= ? ORDER BY due_at LIMIT ?` query.
  - *DynamoDB:* dedicated table `<prefix>_schedules` (`pk` S, `id` S, `PAY_PER_REQUEST`, created by
    `EnsureTables` and removed by `DeleteTables`), item key `pk = "schedule"`,
    `id = "<19-digit dueUnixNano>#<type>#<id>"`. On record `create`/`Update`, the same `TransactWriteItems`
    deletes the previous index item (computed from `old.Schedule` read at the start of `Update`) when its
    sort key changes and puts the new one — cross-table atomic transaction, no new GSI on content tables.
    `DueSchedules` issues one `Query` with `pk = :pk AND id < :upper` where
    `:upper = fmt.Sprintf("%019d#", now.UnixNano()+1)`. Hard `Delete` removes the index item alongside
    claims (and `applyDue` drops an orphaned index entry if the record no longer exists).
  - *Memory:* in-memory map updated under the repository mutex in `Insert`/`Update`/`Delete`.
  - Port `content.ScheduleRepository` (`DueSchedules(ctx, now, limit)` plus
    `DropScheduleEntry(ctx, typ, id)`) implemented by all three built-in repositories. When a record has
    both deadlines, the index `due_at` is `min(PublishAt, ExpireAt)` and the stored item/row keeps both
    timestamps and `schedule_version` so expiry-wins logic has full context after a single index read.
- **Domain operations (`internal/content/schedule.go`):**
  - `SetSchedule(ctx, typ, id, publishAt, expireAt, expectedVersion)` (HTTP `PUT .../schedule`):
    version check on `schedule_version` (and `If-Match` via `checkExpected` on draft revision) returning
    `ErrScheduleVersionMismatch` mapped to HTTP 412; at least one non-nil deadline (else 400); times
    normalised to UTC; when `publishAt` is set, `s.Publishable(ctx, typ, id)` must pass (so unapproved
    drafts on `workflow: approval` types cannot be scheduled — HTTP 409 `ErrNotApproved`). Pins current
    `DraftRevision` (`PinnedSeq`), assigns `Version = nextPublicVersion()`, clears previous `Failure`.
    Writes under `s.lock` via `repo.Update` (which adds a revision carrying the schedule snapshot, so
    schedule state appears in revisions); does **not** change `live` and **not** emit webhooks or snapshot
    deltas. Audit: API/panel callers write an audit event `record.schedule` with UTC deadlines and version
    (where the caller has an audit sink), and worker applications log/audit outcomes.
  - `CancelSchedule(ctx, typ, id, expectedVersion)` (HTTP `DELETE .../schedule?schedule_version=`):
    version-checked clear of `PublishAt`/`ExpireAt`/`Failure` (advancing `Version`), same repository
    transaction removing the due-index row.
  - Manual `Publish` and `Unpublish` also clear pending `PublishAt`/`ExpireAt` (bumping `Version`) inside
    their existing transaction (ADR 0046); `Trash` clears them too so a trashed record cannot auto-publish.
  - `ApplyDueSchedules(ctx, now time.Time, batchSize int)` (explicit worker/reconcile entry point — used by
    local ticker, `umlaut worker schedules` CLI and the Lambda worker handler): reads one bounded batch
    `DueSchedules(ctx, now, batchSize)` (default 50) and calls `applyDueOne` **per record**, taking and
    releasing `s.lock` around each record only — never across the batch and never around public HTTP/S3 I/O.
  - `applyDueOne` checks under `s.lock` that `rec.Schedule != nil && rec.Schedule.Version == entry.Version`
    (idempotency for overlapping workers; a stale worker job after a reschedule/cancel is a no-op):
    - **Expiry wins:** if `ExpireAt != nil && ExpireAt <= now`, unpublish (`Published=false`, `Live=nil`,
      `LiveTranslations=nil`), clear both deadlines and `Failure`, bump `Version` and apply the standard
      post-commit hook after `unlock()` (snapshot delta `Remove` + `ChangeUnpublished` notification).
    - **Publish pinned:** otherwise if `PublishAt != nil && PublishAt <= now`, find revision with
      `Seq == PinnedSeq`, build `cand` with `cand.Data = pinned.Data` and `cand.Translations =
      pinned.Translations` (keeping `rec.Review` so `cand.ReviewState()` verifies the review digest of the
      **pinned** content, not the newer draft!). Check `s.approved(cand)`, `checkData` and `s.refProblems`
      on `cand.Data`:
      - domain failure (validation error, `ErrNotApproved`, reference blockers) → persist
        `Schedule.Failure` with a short reason and clear `PublishAt` (removing it from the due index while
        leaving any future `ExpireAt`? No — if publication failed, clear both pending deadlines on that
        schedule version so nothing fires half a plan, bumping `Version`) and leave `live`/`data` untouched;
        the editor reviews `Failure` and reschedules after fixing the draft;
      - transient storage errors (`repo.Update` failure, reference lookup transport error, missing pinned
        revision due to storage error) → leave `Schedule` untouched (deadline stays in the due index) and
        return the error so the next worker run retries;
      - success → copy pinned data/translations into `Live`/`LiveTranslations` (and publish timestamps)
        **without touching `rec.Data` or `rec.Translations`** (a newer draft stays unpublished draft),
        clear `PublishAt` (keeping a future `ExpireAt` active!), bump `Version` and run the identical
        post-commit hook after `unlock()` as manual `Publish` (snapshot `ApplyDelta` + `record.published`
        webhook).
- **Triggers (amends ADR 0046's 5 s polling rule on Lambda):**
  - *Local `serve` (non-Lambda, i.e. `AWS_LAMBDA_FUNCTION_NAME` unset):* in-process ticker running
    `ApplyDueSchedules` once at startup and every 5 seconds, with cancellable context and `sync.WaitGroup`
    drained in `app.cleanup` (no goroutine leaks). Never started on Lambda.
  - *AWS Lambda:* `deploy/lambda.yaml` adds an `AWS::Events::Rule` with `ScheduleExpression: rate(1 minute)`
    targeting the existing `WorkerFunction` with fixed `Input: '{"task":"schedules"}'` plus an
    `AWS::Lambda::Permission` for `events.amazonaws.com` scoped to the rule ARN (classic EventBridge rule
    needs no scheduler IAM role / `iam:PassRole`). `WorkerFunction` env gains `UMLAUT_SNAPSHOT_BUCKET` (and
    its `WorkerRole` gets `SnapshotWriterPolicyArn` plus DynamoDB content-table item permissions) so
    `cmd/umlaut-worker` builds a full `content.Service` with write lock, snapshot publisher and webhook
    `SQSDispatcher` for non-SQS `{"task":"schedules"}` events. CLI `umlaut worker schedules` in
    `./cmd/umlaut` runs one non-HTTP `ApplyDueSchedules` pass against `--db` or `--dynamodb-prefix` (with
    `--schema` and optional `--snapshot-dir`/`--snapshot-s3` and `--webhooks`) for CI/cron/manual ops use.
- **Panel UI and docs:** editor record page gains a Schedule section (UTC RFC 3339 inputs for `publish_at`
  and `expire_at`, pinned revision label, `schedule_version` hidden field, current deadlines, and a
  visible `Failure` review message; POST `/admin/records/{id}/schedule` and POST
  `/admin/records/{id}/schedule/cancel` (record page links to `/admin/records/{id}/schedule` and follows
  the existing `/admin/records/{id}/usage` pattern so `ServeMux` patterns never overlap `/admin/inbox/...`) guarded by CSRF and `ActionPublish` right, with audit events). API
  docs state the 1-minute granularity on AWS vs 5 seconds locally. Playwright checks desktop walkthrough and
  390 px layout (no horizontal overflow).
