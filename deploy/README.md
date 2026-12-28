# Deploying to AWS

Two CloudFormation stacks (ADR 0051): the public path and the admin plane. Neither has been run
against a real AWS account yet.

```sh
# 1. Public path: bucket and CloudFront.
aws cloudformation deploy --template-file deploy/public-snapshot.yaml --stack-name umlaut-public
aws cloudformation describe-stacks --stack-name umlaut-public --query 'Stacks[0].Outputs'

# 2. Build the function and upload it.
task build:lambda SCHEMA=path/to/content-types.yaml   # FORMS=forms.yaml PRESETS=presets.yaml WEBHOOKS=webhooks.yaml
aws cloudformation package --template-file deploy/lambda.yaml \
  --s3-bucket YOUR_ARTEFACT_BUCKET --output-template-file deploy/dist/packaged.yaml

# 3. Admin plane.
aws cloudformation deploy --template-file deploy/dist/packaged.yaml --stack-name umlaut-admin \
  --capabilities CAPABILITY_IAM --parameter-overrides \
  SnapshotBucket=... SnapshotWriterPolicyArn=... AdminUsername=... AdminPassword=...

# 4. Create the content tables, once and again after adding a collection. The function has no right
#    to create tables. Stop the server with Ctrl-C once it is listening.
go run ./cmd/umlaut serve --schema path/to/content-types.yaml \
  --dynamodb-prefix umlaut --dynamodb-ensure-tables
```

Optional settings are stack parameters: `SmtpUrl` and `SmtpFrom` for mail, `PublicBaseUrl` for password reset links
(deploy once, then again with the panel address from the `AdminUrl` output, without `admin/`), `PreviewSecret` and
`PreviewUrl` for previews, `FormsOrigins` for forms posted from another site, `AdminToken` for scripts.

Webhook change notifications (ADR 0074, `contracts/webhooks.example.yaml`):

- Declare receivers in a YAML file (schema `contracts/webhooks.schema.json`) and pack it with
  `task build:lambda WEBHOOKS=path/to/webhooks.yaml`. `run.sh` then exports `UMLAUT_WEBHOOKS_PATH`.
- Only public transitions emit webhooks (`record.published` on publish/republish and scheduled publish,
  `record.unpublished` on unpublish/expiry, `record.removed` on trash or hard delete of a published record).
  Draft saves never notify. Each `POST` carries `X-Umlaut-Signature: sha256=<hmac>` (secret from `secret_env`
  or `secret`), `X-Umlaut-Delivery` and a small JSON body `{event, type, id, version, at}`; receivers fetch
  the fresh snapshot and deduplicate on `version`.
- On Lambda the HTTP function sends each message synchronously to `WebhookQueue` (`sqs:SendMessage` before
  returning) and `WorkerFunction` (same package, non-HTTP binary `worker`, no Lambda Web Adapter layer)
  consumes it and delivers the HTTP POST. Failed attempts are redelivered by SQS visibility timeout up to
  4 recorded attempts; messages that fail processing 5 times land in `WebhookDLQ` (14-day retention).
- HMAC secrets come from `secret_env`. For multiple webhooks add matching `UMLAUT_WEBHOOK_SECRET_*`
  Secrets Manager dynamic references (`{{resolve:secretsmanager:...}}`) to `Environment.Variables` of
  **both** `Function` and `WorkerFunction`. Anyone with `lambda:GetFunctionConfiguration` can read resolved
  environment values.
- Local `serve` without `UMLAUT_WEBHOOK_QUEUE_URL` uses a bounded in-process worker pool (2 workers, 256
  buffered jobs, max 4 attempts with backoff) that drains and stops when the server shuts down.
- Administrators (`users.manage`) can view the read-only last-100 delivery history at `/admin/webhooks`
  (no URLs, bodies or secrets; URLs in error text become `[url]`). There is no replay button and no REST
  history endpoint.

Scheduled publication and expiry (ADR 0073):

- Schedule UTC deadlines in the panel's **Schedule** page or `PUT /api/v1/{type}/{id}/schedule`. The stack
  creates one EventBridge rule (`ScheduleRule`) on `rate(1 minute)` targeting `WorkerFunction` with input
  `{"task":"schedules"}`. Publication on AWS therefore happens **within one minute** of the chosen UTC time;
  local `serve` runs a 5 s ticker plus a start-up check. Pinned draft revision is published while newer
  draft edits stay draft; expiry wins after downtime; overlapping worker runs are guarded by repository CAS.
- For non-Lambda or manual catch-up runs without an HTTP server use
  `umlaut worker schedules --schema ... --dynamodb-prefix ... --snapshot-s3 ...` (one bounded batch, exits).
- Scheduled publishes/expiry update the public S3 snapshot via incremental deltas and send configured
  webhooks via `WebhookQueue` before the worker invocation returns.

Limits of this setup (state on 2026-12-28 — never deployed to real AWS; ADRs 0069, 0071 and 0072 are
accepted on 2026-12-28 and their implementation branches are in progress):

- **Public media on the snapshot plane (ADR 0069, built in `feat/snapshot-public-media`).** Snapshot writer
  also materialises published preset `.webp` variants and `original` files under versioned `media/<id>/<version>/`
  keys in the public snapshot bucket and writes `assets` URLs into snapshot JSON and `html`. Pass the stack
  parameter `SnapshotPublicUrl` set to `https://` + `DistributionDomainName` from the public-snapshot stack
  so media URLs are absolute CloudFront URLs (otherwise they default to root-relative `/media/...`). Admin
  previews and `/media/` on the server still work as before.
- **No WAF and no OIDC variables wired yet.** The Function URL is public (`AuthType: NONE`) without WAF, and
  `UMLAUT_OIDC_*` variables must be added to the function by hand (Proposed ADR 0072, bead `umlaut-ic8.5`).
- **Schema change gate is SQLite-only.** DynamoDB startup ignores `--accept-schema-change` and stores no
  model baseline (Proposed ADR 0071, bead `umlaut-ic8.4`).
- **Public snapshot sync is incremental outside the write lock (built, ADR 0070).** Publish/unpublish
  write per-record deltas after the DB commit; if S3 delivery fails the record still publishes with
  `public_copy_pending: true` and pending jobs retry on later publishes or reconciliation.
- The function starts with `--skip-startup-sync`. After a change of the content model, rewrite the
  public copy and rebuild slug claims by running `umlaut schema reconcile` once it exists (ADR 0071), or
  today by running the server once with `--snapshot-s3` against the same tables without
  `--skip-startup-sync` (note that slug claims are only reconciled when sync is not skipped).
- Uploads are limited to 4 MiB, the function URL request limit.
- A new access pattern on an existing collection needs its index added to the table by hand.
- Single sign-on needs the `UMLAUT_OIDC_*` variables added to the function.
- A form with `notify` needs `SmtpUrl` and `SmtpFrom`; without them the function does not start.
- The function must reach the mail server. A password reset mail is sent after the response and may be lost when
  Lambda freezes the instance.
