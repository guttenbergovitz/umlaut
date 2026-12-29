---
title: "Change-notification webhooks"
description: "Signed change webhooks: config file, public-change events, HMAC signature, retries and delivery history."
weight: 70
---

<!-- Copied from documentation/reference/webhooks.md by task docs:generate. Edit the source instead. -->

Change-notification webhooks tell an external receiver that published content changed — for example an
Astro or Hugo build runner, a cache purge endpoint, or another system holding a copy of the data. A
webhook is a **small signal, not a data export**: the receiver uses `type` and `id` to fetch the current
public state from the published snapshot or the public REST API (ADR 0035, ADR 0074).

Webhooks are defined in a YAML configuration file, never in the admin panel. They fire **only on
public-visible transitions**, never on draft autosaves or edits.

## Configuration file

Pass the file with `umlaut serve --webhooks path/to/webhooks.yaml` or `UMLAUT_WEBHOOKS_PATH`.

The machine-checked contract is `contracts/webhooks.schema.json` (draft 2020-12) and a commented example
is `contracts/webhooks.example.yaml`:

```yaml
webhooks:
  - name: site-rebuild
    url: https://ci.example.com/hooks/rebuild
    secret_env: CMS_WEBHOOK_SECRET_CI
    events: [record.published, record.unpublished, record.removed]
    types: [pages, articles]
  - name: local-cache-purge
    url: http://127.0.0.1:9090/purge
    secret: local-dev-only-secret
```

Per receiver:

| Field | Required | Rules |
| --- | --- | --- |
| `name` | yes | unique per file, 1–64 characters of `[A-Za-z0-9_-]` starting with a letter or digit |
| `url` | yes | `https://` for remote hosts; plain `http://` only on loopback (`localhost`, `127.0.0.1`, `::1`) for local development. Userinfo (`user:pass@`) is refused |
| `secret` | one of `secret` or `secret_env` | literal HMAC secret (convenient locally; never shown in the panel or history) |
| `secret_env` | one of `secret` or `secret_env` | name of an environment variable containing the HMAC secret — recommended on AWS so Secrets Manager dynamic references in Lambda environment can supply it. Unset or empty variables refuse server start |
| `events` | no | non-empty list of `record.published`, `record.unpublished`, `record.removed`; default all three |
| `types` | no | non-empty list of collection names (such as `articles`); default all collections |

Setting both `secret` and `secret_env`, setting neither, unknown YAML keys, duplicate names and non-https
non-loopback URLs all refuse server start.

## Events and payload

Exactly three event types exist:

| Event | When it fires | `reason` |
| --- | --- | --- |
| `record.published` | `POST .../publish` (including republishing an already published record) or a scheduled publish | omitted |
| `record.unpublished` | explicit unpublish (or scheduled expiry) of a currently published record | omitted |
| `record.removed` | moving a published record to Trash, or hard-deleting a previously published record | `"trashed"` or `"deleted"` |

Draft creation, draft updates, draft translation edits, restoring a draft revision, and unpublishing or
deleting a record that is not currently published emit **nothing**.

Body (`Content-Type: application/json`):

```json
{
  "event": "record.published",
  "type": "pages",
  "id": "01a1b2c3d4e5f60718293a4b5c6d7e8f",
  "version": "1798471200000000001",
  "at": "2026-12-28T10:00:00Z"
}
```

Headers:

- `Content-Type: application/json`
- `X-Umlaut-Signature: sha256=<hex>` — HMAC-SHA256 of the exact raw request body with the webhook's secret.
- `X-Umlaut-Delivery: <id>` — unique ID of this delivery. All retry attempts of the same delivery share the
  same `X-Umlaut-Delivery` value and the same `version`. A later new transition of the record gets a new
  `version` and a new `X-Umlaut-Delivery`.

### Verifying the signature and deduplicating (Go)

```go
func verifyWebhook(secret string, body []byte, header string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(header))
}
```

Receivers should:

1. Verify `X-Umlaut-Signature` against the **raw** body before parsing JSON (use `hmac.Equal` for constant-time comparison).
2. Treat `(event, type, id, version)` — or `X-Umlaut-Delivery` — idempotently. SQS delivery on AWS and
   retries are at-least-once, so a receiver can receive the same signal more than once.
3. Fetch the fresh state itself: read `GET /api/v1/{type}/{id}` from the public API or the `<type>/<id>.json`
   object in the snapshot bucket/directory. Do not rely on the webhook body as the new record content.
4. Return `2xx` quickly (do slow rebuild work in your own queue after acknowledging). Respond `5xx` or
   time out only when you want the attempt retried.

## Delivery, retries and failure handling

Delivery runs **after the database commit and outside the content write lock**. A slow or unreachable
receiver never blocks other editors' writes.

- **On AWS Lambda (`UMLAUT_WEBHOOK_QUEUE_URL` set):** after the record commits, the server sends one
  message per matching webhook to an SQS queue synchronously (`sqs:SendMessage`) before returning the
  editor's HTTP response. The Lambda function is never frozen with an unsent message. The consumer runs as
  a separate non-HTTP worker Lambda (`worker` binary, without the Lambda Web Adapter layer) triggered by
  the queue. Each receiver `POST` has a 5-second timeout. Non-2xx answers and transport errors are retried
  up to 4 recorded attempts via SQS visibility-timeout redelivery (SQS backoff). At attempt 4 a failure
  is recorded as `failed` and the message is acknowledged so history settles; the queue's dead-letter
  queue (`maxReceiveCount: 5`, 14-day retention) catches poison messages that repeatedly fail worker
  processing itself.
- **Locally (`serve` on SQLite or memory, without `UMLAUT_WEBHOOK_QUEUE_URL`):** a bounded in-process pool
  of 2 worker goroutines with a queue of 256 jobs performs the same HTTP `POST` and up to 4 attempts with
  backoff (250 ms, 500 ms, 1 s). The pool drains and stops cleanly at server shutdown. If the local queue
  is full, the overflow is recorded as `failed` instead of spawning unbounded goroutines.
- **Error reported to editors:** if S3 snapshot sync or a webhook handoff fails after the database
  commit, the publish itself still succeeded. SQS handoff failures are recorded in the delivery history
  (and snapshot failures set `public_copy_pending: true` on the record response, ADR 0070).

## Delivery history in the admin panel

Administrators whose account has `users.manage` find **Webhooks** under Administration in the sidebar
(`/admin/webhooks`). It shows the 100 most recent delivery records, newest first:

- time (UTC), webhook configuration name, event, status (`delivered`, `retrying` or `failed`), attempt count,
  and the last error message with **every URL replaced by `[url]`**;
- **never** the target URL, secret, request body or signature;
- **no replay button** — replaying signed bodies is intentionally not offered (ADR 0035).

There is no REST endpoint for delivery history; history lives in the same store as the server's database
(SQLite `webhook_deliveries` table or the DynamoDB identity table partition `webhookhistory`).

## Security checklist for receivers

- Keep the endpoint behind `https` (except loopback development).
- Store the shared HMAC secret in your secret store and rotate it together with the `secret` / `secret_env`
  entry of the webhook configuration (update both sides before retiring an old secret — overlapping
  verification of two secrets belongs to your receiver if you need zero-downtime rotation).
- Apply your own authentication/rate limiting in front of public build triggers in addition to checking
  the HMAC signature, and keep the `X-Umlaut-Signature` comparison constant-time.
