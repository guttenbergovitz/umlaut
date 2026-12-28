# ADR 0074: Change-notification webhooks

- **Status:** Proposed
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
