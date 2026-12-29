---
title: "Configuration"
description: "Every flag and environment variable of umlaut serve."
weight: 10
---

## `umlaut serve`

| Flag | Default | Meaning |
| --- | --- | --- |
| `--schema` | required | the content model file |
| `--addr` | `127.0.0.1:3000` | address to listen on |
| `--db` | none | SQLite file; without it (and without `--dynamodb-prefix`) records are in memory |
| `--accept-schema-change` | off | start even when the model has breaking changes (enforced on both SQLite `--db` and DynamoDB `--dynamodb-prefix`, ADR 0010/0071) |
| `--forms` | `UMLAUT_FORMS_PATH` | forms definition file; without it there are no forms |
| `--webhooks` | `UMLAUT_WEBHOOKS_PATH` | webhooks YAML file for signed change notifications; without it none are emitted |
| `--snapshot-dir` | none | write the public snapshot to this folder (cannot be combined with `--snapshot-s3`) |
| `--snapshot-s3` | none | write the public snapshot to this S3 bucket; not with `--snapshot-dir` |
| `--snapshot-public-url` | `UMLAUT_SNAPSHOT_PUBLIC_URL` | public base URL (e.g. `https://d123.cloudfront.net`) used for media URLs in snapshot `assets` and rich-text `html`; without it URLs are root-relative `/media/...` |
| `--dynamodb-prefix` | none | keep records in DynamoDB tables with this prefix; not with `--db` |
| `--dynamodb-ensure-tables` | off | create missing DynamoDB tables on start (for local/dev convenience) |
| `--skip-startup-sync` | off | skip rewriting public snapshot objects and slug claims on start (used on Lambda) |

> **Schema gate scope (ADR 0071):** breaking-change checks (`schema.Diff` against the last applied model) run on SQLite `--db` and DynamoDB `--dynamodb-prefix` (baseline stored in the `<prefix>_identity` table under reserved key `pk="schema", sk="applied_model"`). In-memory mode (neither flag) has no baseline store. Baseline is saved only after server assembly succeeds. Lambda cold starts never create tables or run full sync; run `umlaut schema apply` from CI with deploy credentials before deploying. On Lambda override once for a planned breaking release with stack parameter `AcceptSchemaChange=true` (or `UMLAUT_ACCEPT_SCHEMA_CHANGE=true`), then set it back to `false`.

## Lambda runtime behavior

When environment variable `AWS_LAMBDA_FUNCTION_NAME` is set (as on AWS Lambda), `serve` applies a Function URL middleware that restores the client IP (behind CloudFront from the address CloudFront appended to `X-Forwarded-For`, otherwise from the Lambda request context, then deleting spoofable `X-Forwarded-For`/`X-Real-Ip` headers) and marks requests as HTTPS so session cookies are `Secure`. When `UMLAUT_ORIGIN_SECRET` is non-empty (set by the stack from Secrets Manager), it first verifies the `X-Umlaut-Origin-Secret` header in constant time and answers `403` without running the app if missing/wrong (so direct Function URL requests cannot bypass CloudFront/WAF), then deletes that header. On Lambda public `/api/v1/forms/` endpoints are mounted only with `UMLAUT_PUBLIC_FORMS_ENABLED=true` and non-empty `UMLAUT_FORMS_ORIGINS` (ADR 0072). On non-Lambda reverse proxies see [Deploying umlaut](../../getting-started/deploying/) for TLS and cookie behavior.

## Environment variables

| Variable | Meaning |
| --- | --- |
| `UMLAUT_ADMIN_USERNAME` | login of the first administrator, created once |
| `UMLAUT_ADMIN_PASSWORD` | password of the first administrator |
| `UMLAUT_ADMIN_TOKEN` | bearer token for REST writes; at least 32 characters, or the server refuses to start; without it writes are disabled |
| `UMLAUT_ACCEPT_SCHEMA_CHANGE` | `true` or `1` overrides the schema-change gate on either backend (same as `--accept-schema-change`; on Lambda wired to `AcceptSchemaChange` parameter) |
| `UMLAUT_TRUSTED_PROXIES` | proxy addresses whose forwarded client address is trusted for rate limits and whose forwarded `https` protocol marks session cookies `Secure` |
| `UMLAUT_TOTP_KEY` | base64 key, 32 bytes once decoded, that seals second-factor secrets; without it a second factor cannot be set up |
| `UMLAUT_PREVIEW_SECRET` | key, at least 32 bytes, that signs draft preview tokens; without it previews are off and the admin shows no preview link |
| `UMLAUT_PREVIEW_URL` | address drafts open at, for types without `preview_url`; needs the preview secret |
| `UMLAUT_FORMS_PATH` | forms definition file, as `--forms` |
| `UMLAUT_WEBHOOKS_PATH` | webhooks definition file, as `--webhooks` (see [webhooks reference](../webhooks/)) |
| `UMLAUT_WEBHOOK_QUEUE_URL` | SQS queue URL for durable webhook handoff on Lambda (set by the stack); without it local `serve` uses a bounded in-process worker pool |
| `UMLAUT_FORMS_ORIGINS` | sites whose pages may post submissions, comma-separated |
| `UMLAUT_SMTP_URL` | mail server, `smtp://user:password@host:587` or `smtps://`; needed for form notifications and password reset |
| `UMLAUT_SMTP_FROM` | sender address for mail (shared by SMTP and SES v2; required when `UMLAUT_SES_REGION` is set) |
| `UMLAUT_SES_REGION` | when set, send mail via Amazon SES v2 HTTPS API (port 443, IAM credentials) in this region instead of `UMLAUT_SMTP_URL` (ADR 0072); verify the sender identity in SES |
| `UMLAUT_ORIGIN_SECRET` | expected value of the `X-Umlaut-Origin-Secret` header on Lambda (set via Secrets Manager dynamic reference on the stack); requests without it get `403` |
| `UMLAUT_PUBLIC_FORMS_ENABLED` | on Lambda only (`AWS_LAMBDA_FUNCTION_NAME` set): `true` (with non-empty `UMLAUT_FORMS_ORIGINS`) enables mounting public `/api/v1/forms/` routes; off by default on stacks |
| `UMLAUT_PUBLIC_BASE_URL` | the panel's https address; with a mail server, turns on password reset |
| `UMLAUT_MEDIA_S3_BUCKET` | keep uploaded originals in this S3 bucket instead of a folder |
| `UMLAUT_MEDIA_S3_PREFIX` | key prefix inside that bucket |
| `AWS_*` | read by the AWS SDK; `AWS_ENDPOINT_URL_DYNAMODB` and `AWS_ENDPOINT_URL_S3` point at LocalStack |
| `UMLAUT_CATALOGUE` | `1` serves the component catalogue at `/dev/catalogue`, with `?theme=royal\|dark\|light`; off by default |
| `UMLAUT_MEDIA_PATH` | folder for originals and derivative cache; default `media` |
| `UMLAUT_MEDIA_MAX_BYTES` | upload limit in bytes; default 20 MiB |
| `UMLAUT_MEDIA_PRESETS` | YAML file replacing the built-in presets |
| `UMLAUT_SNAPSHOT_PUBLIC_URL` | public base URL of the snapshot CloudFront/directory host for media URLs in snapshot output (see [snapshot format](../snapshot/)) |
| `UMLAUT_OIDC_ISSUER_URL` | OpenID Connect provider; with the three variables below, turns on single sign-on. Must be https (localhost may use http) |
| `UMLAUT_OIDC_CLIENT_ID` | client ID registered with the provider |
| `UMLAUT_OIDC_CLIENT_SECRET` | client secret registered with the provider |
| `UMLAUT_OIDC_REDIRECT_URL` | `https://<host>/admin/sso/callback`, as registered with the provider |
| `UMLAUT_OIDC_AUTO_PROVISION` | `true` creates an account for an unknown verified address; default `false` |
| `UMLAUT_OIDC_DEFAULT_ROLE` | role of a provisioned account; required with auto-provisioning and never `admin` |

Passwords and tokens belong in the environment or a secret store, not in the command line history.

## `umlaut admin reset-password` (SQLite only)

Reads the new password from standard input: `umlaut admin reset-password --db umlaut.db --login root --password-stdin`. Works only against SQLite `--db` files (not DynamoDB); ends the account's sessions and API tokens. See [accounts and roles](../../user-guide/accounts/).

## `umlaut admin set-email` (SQLite only)

Sets an account's address: `umlaut admin set-email --db <file> --login <login> --email <address>`. Works only with SQLite `--db`; on DynamoDB set the address on the user's page in the admin panel.

## `umlaut schema apply` and `umlaut schema reconcile`

Non-HTTP operational commands (ADR 0071) — run from a release machine or CI job with deploy credentials; neither starts an HTTP server:

- `umlaut schema apply --schema <model.yaml> (--db <sqlite.db> | --dynamodb-prefix <prefix>) [--accept-breaking]` — on DynamoDB creates missing tables (content tables, shared `_schedules`, `_identity`), adds missing declared pattern GSIs one at a time waiting for `ACTIVE` (and backfills their precomputed item keys on existing records), reports created tables and added GSIs on stdout, applies the ADR 0010 schema gate (refusing breaking changes unless `--accept-breaking` is given, keeping the previous baseline) and saves the new baseline. On SQLite checks the gate first, ensures access pattern indexes and saves the baseline. Runtime Lambda roles intentionally lack `CreateTable`/`UpdateTable`/`DeleteTable`; use deploy credentials for `schema apply`.
- `umlaut schema reconcile --schema <model.yaml> (--db <sqlite.db> | --dynamodb-prefix <prefix>) [--snapshot-dir DIR | --snapshot-s3 BUCKET]` — rebuilds the public snapshot (when a sink is set) via `SyncPublic` and rebuilds slug claims via `ClaimExisting`, both under the installation write lock (`dynamostore` cross-instance lock on DynamoDB). Prints counts and any slug conflicts.

## `umlaut worker schedules`

Applies one bounded batch of due scheduled publications and expiries without starting an HTTP server (see [Scheduled publication](scheduled-publication/)):

`umlaut worker schedules --schema <model.yaml> (--db <sqlite.db> | --dynamodb-prefix <prefix>) [--snapshot-dir DIR | --snapshot-s3 BUCKET] [--webhooks <webhooks.yaml>] [--limit N]` (default `--limit` is 50). Prints `applied N due schedules`. On AWS Lambda the `WorkerFunction` also handles the `{"task":"schedules"}` event from the stack's `rate(1 minute)` EventBridge rule.

## `umlaut --version`

Prints the release version.
