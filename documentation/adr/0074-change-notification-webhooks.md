# ADR 0074: Change-notification webhooks

- **Status:** Accepted
- **Date:** 2026-12-28

This proposal narrows and adapts ADR 0035 (webhooks and delivery history) to the change-notification
use case on Lambda. It takes effect only when the owner changes the status to `Accepted` (owner gate
`umlaut-8xt`; implementation task `umlaut-tdt.29`). The owner confirmed on 2026-12-28 that notifying
a receiver that a change happened is an important requirement. When accepted, mark ADR 0035 as
`Superseded in part by 0074` in its header and in `documentation/adr/README.md` (event scope and
delivery execution only; config-based endpoints, HMAC signing and redacted read-only history stand).

## Context

The owner's requirement is specific: **notify a receiver that a change occurred.** The receiver then
fetches the current published state itself (from public snapshot objects or the public API). It is
not a change-data-capture stream delivering full record deltas, and not a generic webhook
management platform.

ADR 0035 (Accepted) already chose Option 3: webhooks defined in configuration (name, target URL,
secret), **not** in the admin panel; asynchronous HTTP `POST` with signed bodies and a limited number
of retries; a read-only page of the 100 most recent deliveries showing time, name, event, status,
attempts and last error, with body, signature and URL hidden and URLs inside error text replaced by
`[url]`; no retry/replay button in the panel.

Two things in ADR 0035 need adjustment for umlaut's architecture:

1. **Event scope.** ADR 0035 says "on content events". Naively emitting on every content write (or
   consuming raw DynamoDB Streams on content tables) fires on draft saves and autosaves — an editor
   writing a paragraph would trigger external rebuilds twenty times. A change notification for
   published content must fire only when the **public (`live`) state** changes. It must also fire
   when publication happened *via a schedule* (ADR 0073), not only on manual button presses.
2. **Delivery execution on Lambda.** Delivering via `go client.Post(...)` after the HTTP response
   risks being killed when Lambda freezes the instance (the exact bug already recorded in `umlaut-02c`
   for reset e-mail). Holding the content write lock while making external HTTP requests would
   serialise editors behind a slow third-party server. ADR 0053 also rejects running an unbounded SQL
   outbox worker loop inside the editor process.

## Options considered

### Option A: Narrow `ChangeNotifier` port — SQS handoff on AWS, bounded local worker on SQLite/memory

Domain service records an event of a small set of public-change transitions and calls a narrow
`ChangeNotifier` interface **after the database commit and outside the write lock**. On Lambda,
`ChangeNotifier` sends a message to **Amazon SQS** (`SendMessage` completes in tens of milliseconds,
before the Lambda handler returns — durable AWS-side handoff). A consumer (same binary in worker
mode, or a small queue-triggered Lambda handler with reserved concurrency) sends the HTTP `POST`
with timeout, bounded retries and backoff via SQS visibility timeout/redrive policy (DLQ for poison
messages), and records delivery outcomes. On local SQLite/memory, the notifier feeds a bounded
in-process worker (started in `serve` with proper context cancellation, draining on shutdown) that
performs the same POST/retry logic and writes the same history store.

- Benefits:
  - Editor request pays only one fast SQS call on AWS (or an in-memory channel send locally); a slow
    or dead receiver never blocks the editor or holds the content write lock.
  - No lost notifications from Lambda freeze; SQS retry/DLQ handles flaky receivers without a custom
    background scheduler loop.
  - LocalStack already runs SQS (`docker/compose.yml` / Taskfile `dev:up` mentions SQS), so the AWS
    adapter can be tested locally; same domain code path for manual and scheduled publishes.
- Costs and risks: adds an SQS queue (with DLQ) and IAM `sqs:SendMessage` (editor role) / `sqs:*` poll
  permissions (consumer role) to CloudFormation. At editorial event volumes SQS cost is effectively
  zero-cent (pennies at most per month).

### Option B: Synchronous HTTP POST before returning the response

Perform `POST` inline after commit with a short timeout (e.g. 2 s) before returning to the editor.

- Benefits: no queue infrastructure.
- Costs and risks: a hanging receiver adds seconds to every editor publish; no retry without holding
  the editor response open longer; receiver outage degrades editor work directly. Poor fit for
  external endpoints not under the customer's control.

### Option C: Post-response goroutine or in-process polling loop

Rejected: Lambda freezes drop post-response goroutines (already observed risk `umlaut-02c`); polling
loops inside the editor process contradict ADR 0053 and serverless instance lifecycle.

## Decision

Proposed: **Option A**, with the following fixed scope:

1. **Events (public-change seam only).** Exactly three event types emitted when public `live` state
   changes, and never on draft-only changes (create draft, update draft, save translation draft,
   restore draft revision, schedule/reschedule without publish):
   - `record.published` — a record became public or its published `live` copy changed (manual
     `Publish`, scheduled publish per ADR 0073, republish). Payload version identifies the new
     public version.
   - `record.unpublished` — explicit unpublish or expiry removed a published record from `live`.
   - `record.removed` — a previously published record was trashed or deleted, removing it from public
     visibility (payload `reason: "trashed" | "deleted"` if helpful to receiver).
2. **Payload and signature.** Small JSON signal body only:
   `{"event": "...", "type": "<collection>", "id": "<id>", "version": "<public version marker>", "at": "<RFC3339 UTC>"}`
   where `version` is a monotonic/unique marker of that public transition (e.g. `LastPublishedAt`
   plus publication sequence or revision seq from repository — implementation pins one deterministic
   field so receivers can deduplicate identical deliveries). Receivers use `type` + `id` to pull fresh
   public data and treat repeated events for the same version idempotently. Body is signed with
   HMAC-SHA256 using the webhook's configured secret, sent in a documented signature header (e.g.
   `X-Umlaut-Signature: sha256=<hex>`) plus `Content-Type: application/json` and a delivery/event ID
   header for idempotency. Bodies, signatures and full target URLs are never logged or stored in
   history (ADR 0035).
3. **Configuration (unchanged from ADR 0035).** Webhooks are declared in configuration (a webhooks
   YAML file alongside forms, or stack parameters/env for a single receiver — choose one canonical
   file mechanism `UMLAUT_WEBHOOKS_PATH` / `--webhooks` before contract commit, consistent with
   `--forms`). Each entry has `name`, `url`, `secret` (secret from env/Secrets Manager reference
   where practical), and optional filter of event types/collections (default: all three public
   events). No settings CRUD screen in the admin panel. Only receivers with a configured secret over
   `https` are allowed outside localhost (HTTP permitted for loopback tests/dev only, like
   `checkBaseURL` rules for local addresses).
4. **Delivery, retries and history (per ADR 0035).** Consumer performs HTTP `POST` with a short
   per-request timeout (e.g. 5 s, total attempt deadline bounded). Non-2xx or transport errors are
   retried a small bounded number of times (e.g. up to 4 attempts with backoff, never an infinite
   loop). On AWS use SQS visibility-timeout redelivery with `maxReceiveCount` to a DLQ (or explicit
   scheduled retry messages with an `attempt` count so retries are bounded without busy-waiting).
   Each outcome (success, retry scheduled, failed after final attempt) is recorded in a bounded
   store keeping the latest 100 delivery records (SQLite table and DynamoDB identity-table items),
   shown on a read-only panel page per ADR 0035 (visible to users allowed to manage users or a
   suitable admin grant, no secrets, URL redacted to name). No manual replay button in v1. In-process
   local worker is bounded (small fixed concurrency, bounded queue; if queue is full locally it
   still records failure rather than spawning unbounded goroutines).
5. **Ordering and consistency with ADR 0070/0073.** The notifier is invoked on the same post-commit
   public-change hook that updates the public snapshot copy, **outside** the installation write lock.
   Handing a message to SQS (or local durable/bounded queue) must complete (or return a clear logged
   notifier error recorded for retry/reconcile) before the editor's HTTP handler returns so Lambda
   cannot freeze with an unsent message. Duplicate deliveries remain possible and receivers must
   tolerate them (already stated in ADR 0035 consequences).

## Consequences

- Adds SQS queue + DLQ and consumer wiring to `deploy/` templates and IAM permissions scoped to that
  queue ARN; consumer may run as a separate small Lambda handler on the same packaged image or a
  scheduled/triggered invocation — entry mode documented before code so it works cleanly with the
  Lambda Web Adapter setup.
- New Go standard-library HMAC signing (`crypto/hmac`, `crypto/sha256`) needs no new dependency;
  SQS client uses already-required `aws-sdk-go-v2` module family (new service module
  `service/sqs` added to `go.mod` — justified here for durable cross-instance handoff on Lambda).
- Follow-up beads: implementation `umlaut-tdt.29` (blocked by owner gate `umlaut-8xt`). Contract-first
  applies to config file schema and any REST route for listing delivery history if exposed via API
  (panel page follows ADR 0017). LocalStack CI (`umlaut-86v`) can include the SQS adapter test.


## Implementation scope note (2026-12-28)

Accepted by the human owner on 2026-12-28 alongside ADRs 0073, 0069, 0071 and 0072 (owner gates
`umlaut-8xt` and `umlaut-6ow` closed by the owner; implementation bead `umlaut-tdt.29`). Concrete
decisions fixed before implementation code:

- **Canonical config mechanism:** YAML file loaded with `serve --webhooks PATH` or
  `UMLAUT_WEBHOOKS_PATH` (consistent with `--forms` / `UMLAUT_FORMS_PATH`). Machine-checked contract:
  `contracts/webhooks.schema.json` plus `contracts/webhooks.example.yaml`. Each entry has a unique
  `name`, a `url` (`https` required; plain `http` allowed only for loopback hosts `localhost`,
  `127.0.0.1`, `::1`), **exactly one** of `secret` or `secret_env` (`secret_env` names an environment
  variable holding the HMAC secret, which supports Secrets Manager dynamic references in Lambda
  environment without putting secrets in the YAML file), and optional `events` / `types` filters.
- **Public-change seam and events:** `content.Service` gains a narrow `ChangeNotifier` port called
  **after the repository commit and after releasing the installation write lock**. Exactly one signal
  per public transition: `record.published` on manual (and later scheduled) `Publish` or republish;
  `record.unpublished` on `Unpublish` (or scheduled expiry) of a currently published record;
  `record.removed` (`reason: "trashed"`) on `Trash` of a published record, and `record.removed`
  (`reason: "deleted"`) on hard `Delete` of a previously published record. Draft saves, translation
  drafts, restoring a draft revision, scheduling without publishing, and unpublishing/trashing/deleting
  an already-unpublished draft emit **nothing**. Notifier failures never change the HTTP status of the
  already-committed write; they are recorded in the delivery history.
- **Payload, version and signature:** JSON body
  `{"event","type","id","version","at","reason"?}` with `at` in RFC3339 UTC and `version` equal to the
  decimal string of the monotonic per-service public change version (`nextPublicVersion()`, the same
  monotonic sequence already used by ADR 0070 delta jobs, so version identifies this exact public
  transition and deduplicates retries of it). Headers: `Content-Type: application/json`,
  `X-Umlaut-Signature: sha256=<hex HMAC-SHA256(secret, body)>` and `X-Umlaut-Delivery: <delivery-id>`
  (one stable ID per delivery to one webhook, shared by all retry attempts of that delivery).
- **Delivery handoff and worker entry point (no LWA conflict):**
  - *Local (SQLite or memory, `UMLAUT_WEBHOOK_QUEUE_URL` unset):* a bounded in-process worker pool in
    `internal/webhook` (2 worker goroutines, buffered queue capacity 256, non-blocking enqueue; a full
    queue records a `failed` history row immediately rather than spawning goroutines). Each delivery
    makes up to 4 attempts with backoff (250 ms, 500 ms, 1 s) and a 5 s per-request timeout. The pool
    starts in `serve` with its own cancellable context and is drained/stopped with `sync.WaitGroup` in
    `app.cleanup` before the database closes (no goroutine leaks past shutdown).
  - *AWS (`UMLAUT_WEBHOOK_QUEUE_URL` set):* `SQSDispatcher` calls `sqs:SendMessage` **synchronously**
    for each matching webhook inside the post-commit hook (outside the content write lock), so the SQS
    handoff completes before the editor's HTTP handler returns. Messages carry only
    `delivery_id`, `webhook` (config name) and the JSON `payload` — never the target URL or secret.
    Consumer resolves URL and secret locally from the loaded config by `webhook` name.
  - *Consumer Lambda:* a separate small binary `./cmd/umlaut-worker` built to `deploy/dist/lambda/worker`
    using `github.com/aws/aws-lambda-go/lambda` (new module justified here: official custom-runtime loop
    with native `events.SQSEvent` and `events.SQSBatchResponse` `ReportBatchItemFailures` support, run
    **without** the Lambda Web Adapter layer so it never conflicts with `run.sh` and `AWS_LWA_PORT`).
    `deploy/lambda.yaml` adds `WorkerFunction` (`Handler: worker`, same `Code: dist/lambda`, no LWA
    layer/`AWS_LAMBDA_EXEC_WRAPPER`), `WebhookQueue` (`VisibilityTimeout: 45`, redrive to `WebhookDLQ`
    with `maxReceiveCount: 5`), `WebhookDLQ` (14-day retention) and an `AWS::Lambda::EventSourceMapping`
    (`BatchSize: 10`, `FunctionResponseTypes: [ReportBatchItemFailures]`). Consumer handles SQS batches
    per message independently: non-2xx/transport failures before attempt 4 report that message in
    `BatchItemFailures` so SQS visibility timeout redelivers it; attempt `ApproximateReceiveCount` (>= 1)
    drives the recorded `attempts` count; on attempt >= 4 (or success) it records the final outcome and
    acknowledges the message so `failed` history is not overwritten by endless redeliveries.
  - The same consumer function (`webhook.HandleSQS` logic over a queue API interface) is also callable
    in a CLI/local drain mode for tests; its HTTP delivery core and history writes are shared 100%
    with the local worker.
- **Retries cap locally vs SQS:** local max 4 attempts (`MaxAttempts = 4`); on SQS history records
  `failed` at `attempt >= 4` and acknowledges to stop redelivery, with DLQ catching worker exceptions.
- **History and panel (no REST API addition):** bounded to the latest 100 delivery records in
  `webhook.MemoryHistory`, SQLite table `webhook_deliveries` (upsert by delivery ID, trim beyond 100)
  and DynamoDB identity table partition `pk = "webhookhistory"` (`sk` = `<19-digit UnixNano>-<deliveryID>`
  so `Query` descending `LIMIT` reads newest first with no Scan; constant `sk` per delivery for in-place
  updates). `Delivery.ID` itself has the sortable `<19-digit UnixNano>-<rand>` form. Only time, webhook
  name, event, status (`delivered` / `retrying` / `failed`), attempts and redacted `LastError` (every URL
  replaced by `[url]`) are stored. Panel page `GET /admin/webhooks` (HTML via templ, ADR 0017) requires
  `users.manage`, shows no body, signature, secret or URL, and has no replay button. Per ADR 0035 no REST
  history endpoint is added, so `contracts/openapi.yaml` is unchanged in this wave. SQS adapter tests
  run against LocalStack SQS (`UMLAUT_SQS_ENDPOINT`) and in the CI `localstack` job.
