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

# 4. Provision DynamoDB tables/GSIs and save the schema baseline from CI or your release machine
#    (never by running a local HTTP server and pressing Ctrl-C). Use an IAM principal with
#    CreateTable/UpdateTable/DescribeTable rights — the runtime Lambda role has none of those.
#    Build/run the non-HTTP subcommand with AWS credentials and region in the environment:
go run ./cmd/umlaut schema apply --schema path/to/content-types.yaml --dynamodb-prefix umlaut

# After a model or data change also rebuild the public snapshot and slug claims (no HTTP port):
go run ./cmd/umlaut schema reconcile --schema path/to/content-types.yaml --dynamodb-prefix umlaut \
  --snapshot-s3 "$(aws cloudformation describe-stacks --stack-name umlaut-public --query 'Stacks[0].Outputs[?OutputKey==`BucketName`].OutputValue' --output text)"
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

Limits and operational rules of this setup (never deployed to real AWS yet; ADR 0071 and ADR 0069 are
built on the local stacked branches awaiting batch merge; ADR 0072 implementation is next):

- **Public media on the snapshot plane (ADR 0069, built in `feat/snapshot-public-media`).** Snapshot writer
  also materialises published preset `.webp` variants and `original` files under versioned `media/<id>/<version>/`
  keys in the public snapshot bucket and writes `assets` URLs into snapshot JSON and `html`. Pass the stack
  parameter `SnapshotPublicUrl` set to `https://` + `DistributionDomainName` from the public-snapshot stack
  so media URLs are absolute CloudFront URLs (otherwise they default to root-relative `/media/...`). Admin
  previews and `/media/` on the server still work as before.
- **No WAF and no OIDC variables wired yet (ADR 0072 next).** The Function URL is public (`AuthType: NONE`)
  without WAF until the ADR 0072 wave lands (its branch will wire CloudFront + WAF, Secrets Manager and OIDC
  env from parameters). OIDC variables can also be added to `Function.Environment` by hand today.
- **Schema change gate runs on both backends (ADR 0010, ADR 0071).** `serve --dynamodb-prefix` compares the
  model against the baseline in `<prefix>_identity` (`schema.Diff`) and refuses breaking changes unless
  `--accept-schema-change` or `UMLAUT_ACCEPT_SCHEMA_CHANGE=true` (stack parameter `AcceptSchemaChange`) is set.
  Baseline is written only after server assembly succeeds. Cold starts on Lambda do **not** create tables or
  run full sync.
- **Schema change procedure:**
  1. Run `umlaut schema apply --schema ... --dynamodb-prefix ...` from CI/release credentials. If it refuses
     breaking changes, review them and re-run with `--accept-breaking` only after checking data compatibility.
  2. Deploy the stack (`aws cloudformation deploy ...`).
  3. Run `umlaut schema reconcile --schema ... --dynamodb-prefix ... --snapshot-s3 ...` once from CI/release
     credentials to rebuild the public copy and slug claims under the installation write lock.
  `--dynamodb-ensure-tables` on `serve` is kept **only** for local development (`task demo:up` / LocalStack).
- Uploads are limited to 4 MiB, the function URL request limit (until ADR 0072's edge topology is deployed).
- A form with `notify` needs `SmtpUrl` and `SmtpFrom`; without them the function does not start. Mail transport
  on AWS moves to SES v2 in the ADR 0072 wave, including synchronous password-reset send (no post-response goroutine).
