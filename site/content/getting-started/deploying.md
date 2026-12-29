---
title: "Deploying umlaut"
description: "Running umlaut in production with SQLite, and the current state of the AWS Lambda, DynamoDB, S3 and CloudFront templates."
weight: 30
---

umlaut has two ways to run: as one server process with SQLite (self-hosted or a single VM/container), or on AWS as a Lambda editor plane with DynamoDB, S3 and CloudFront (ADR 0051).

## 1. Self-hosting with SQLite

### What you run

One process with persistent paths:

```sh
export UMLAUT_ADMIN_USERNAME=root
export UMLAUT_ADMIN_PASSWORD=from-a-secret-manager
export UMLAUT_ADMIN_TOKEN=at-least-32-characters-or-leave-unset
export UMLAUT_TRUSTED_PROXIES="127.0.0.1"   # only the proxy addresses you actually run
bin/umlaut serve \
  --schema /etc/umlaut/content-types.yaml \
  --db /var/lib/umlaut/umlaut.db \
  --snapshot-dir /srv/umlaut-public/snapshot \
  --addr 127.0.0.1:3000
```

- Put `UMLAUT_MEDIA_PATH` on persistent disk too (default `media/`): original uploads and the derivative cache live under it.
- `--snapshot-dir` lets a static generator (or a lightweight web server hosting static files) read published output. Keep your public static HTML host separate from the editor panel.
- Without `--forms` (or `UMLAUT_FORMS_PATH`) no public form endpoints exist.

### HTTPS, cookies and proxies — read before going live

- Session cookies are `HttpOnly`, `SameSite=Strict` and `Secure` when umlaut receives the request over TLS directly **or** from an address in `UMLAUT_TRUSTED_PROXIES` that forwards `X-Forwarded-Proto: https` (the rightmost entry in the header). `X-Forwarded-Proto` from any address **not** listed in `UMLAUT_TRUSTED_PROXIES` is ignored.
- Behind an nginx, Caddy or load-balancer HTTPS proxy: set `UMLAUT_TRUSTED_PROXIES` to your proxy's IP addresses and configure the proxy to pass `X-Forwarded-Proto https` (and `X-Forwarded-For`). Then sign-in and form rate limits count the visitor's real address rather than the proxy's address, and cookies are marked `Secure` on HTTPS requests. Always run the proxy with HTTPS redirection so browsers send cookies over TLS.

### Schema changes, backups and admin CLI on SQLite

- Breaking model changes refuse start on both SQLite (`--db`) and DynamoDB (`--dynamodb-prefix`). `--accept-schema-change` (or `UMLAUT_ACCEPT_SCHEMA_CHANGE=true`) overrides after you check the data (ADR 0010, ADR 0071).
- Back up the SQLite file consistently (for example with SQLite's online backup API or by stopping the writer process before copying the file) together with `UMLAUT_MEDIA_PATH`. Revisions and uploads are part of the same dataset.
- `umlaut admin reset-password --db …` and `umlaut admin set-email --db …` **work only with SQLite `--db`**. On a DynamoDB installation use the panel and REST user management instead.

## 2. AWS serverless (ADR 0051)

The intended production topology has two separate public surfaces:

- **Public site (static):** HTML built by your external SSG from snapshots and media, served from S3 + CloudFront. Visitors never invoke CMS code or DynamoDB.
- **Editor plane (on demand):** the umlaut binary running on AWS Lambda behind CloudFront with AWS WAF and an origin-verification header (ADR 0072; Function URL direct calls answer `403`), using DynamoDB for records, identity and shared sign-in state (ADR 0054), S3 for private media originals and the public snapshot/media objects, and SES v2 (or SMTP) for mail.

### What exists today

All templates and code below are in the repository and pass `cfn-lint` / local verification, **but have never been deployed to a real AWS account**:

- [`deploy/public-snapshot.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/public-snapshot.yaml) — private S3 snapshot bucket, CloudFront with Origin Access Control, and a least-privilege writer policy.
- [`deploy/lambda.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/lambda.yaml) — admin Lambda (`provided.al2023`, arm64) using the Lambda Web Adapter layer behind CloudFront + WAF, non-HTTP `worker` Lambda for SQS webhook batches and `rate(1 minute)` EventBridge scheduled-publication runs, webhook SQS queue + DLQ, DynamoDB identity table with TTL, private media S3 bucket, Secrets Manager resources and IAM roles without table-creation rights. The stack also carries the accepted WAF fixed monthly fee (~$5/month base plus usage) and deploys its CloudFront-scope WAF in `us-east-1`.
- [`deploy/run.sh`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/run.sh) and `task build:lambda` — package the binary and YAML files for Lambda. `task demo:up` exercises the application on LocalStack with S3, DynamoDB and SMTP.

Deployment commands and parameter details are maintained in
[`deploy/README.md`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/README.md). The short version is:

1. Deploy `public-snapshot.yaml` (`aws cloudformation deploy`).
2. Build the function with `task build:lambda SCHEMA=… FORMS=… PRESETS=…` and package/upload it with `aws cloudformation package`.
3. Deploy `deploy/dist/packaged.yaml` with `AdminUsername`, `AdminPassword`, `SnapshotBucket` and `SnapshotWriterPolicyArn`.
4. Run `umlaut schema apply --schema … --dynamodb-prefix …` from CI or your release machine with table-management credentials (non-HTTP CLI, creates tables and missing GSIs, saves baseline after the schema gate), then after model changes run `umlaut schema reconcile` once.

### AWS templates state today — verified locally, not yet deployed to real AWS

Built and verified by unit tests, LocalStack integration tests, `cfn-lint` and CI (see ADRs 0069–0074, all accepted on 2026-12-28):

| Area | State in `deploy/` and code |
| --- | --- |
| Public media and images | Preset `.webp` variants and originals of **published** media are written to the public snapshot bucket under versioned `media/<id>/<version>/` keys and referenced from `assets` and `html` in snapshots (ADR 0069). Pass `SnapshotPublicUrl` (`https://` + public `DistributionDomainName`) for absolute CDN URLs. |
| Edge protection and WAF | Admin `CloudFront` distribution with `CachingDisabled` for panel/API, WAF `AWSManagedRulesCommonRuleSet` plus a rate-based IP rule on `POST` to login/auth/forms, and `X-Umlaut-Origin-Secret` checked in constant time (direct Function URL requests get `403`). Accepts WAF's fixed monthly cost (~$5 base + usage) and `us-east-1` WAF scope placement (ADR 0072). |
| OIDC and break-glass | Stack parameters wire all `UMLAUT_OIDC_*` env variables. Local password break-glass login remains per ADR 0047. |
| Secrets | Origin verification secret is generated in Secrets Manager; non-empty secret parameters become Secrets Manager secrets referenced via dynamic references in Lambda env. Operators with `lambda:GetFunctionConfiguration` can read resolved env values — restrict that permission. |
| Schema gate & provisioning | ADR 0010 breaking-change gate runs on both SQLite and DynamoDB (baseline in `<prefix>_identity`, saved after successful build). Explicit non-HTTP CLI `umlaut schema apply` (tables/GSIs, GSI backfill and item-key backfill) and `umlaut schema reconcile` run from CI/release credentials — never via a laptop `serve` + Ctrl-C. |
| Publish fan-out and webhooks | Incremental per-record snapshot deltas outside the write lock with dirty markers and `public_copy_pending` (ADR 0070); HMAC change webhooks on public transitions via synchronous SQS handoff before HTTP return and a non-LWA worker Lambda with DLQ (ADR 0074). |
| Scheduled publication | Pinned-revision schedule with `schedule_version` CAS, expiry-wins and approval checks; EventBridge `rate(1 minute)` rule to worker on AWS, 5 s ticker locally (ADR 0073). |
| Slug claim atomicity | Atomic slug claims and schedule/claim writes in single DynamoDB transactions with condition checks. |
| Password reset and form mail | Password reset sent synchronously before response (fixes freeze loss risk `umlaut-02c`) with a 500 ms non-enumeration timing floor. Form mail sent synchronously after persistence with a bounded timeout. SES v2 over HTTPS via IAM (`SesRegion`) or SMTP locally (`SmtpUrl`). |
| Public forms boundary | Public `/api/v1/forms/` on Lambda is off unless both `EnablePublicForms=true` and `FormsOrigins` are set; only declared forms routes exist (body limit, honeypot, per-IP limit and WAF rate rule). |
| Upload size | Upload limit on the stack is 4 MiB (`UMLAUT_MEDIA_MAX_BYTES`), set conservatively for Function URL origins (CloudFront allows larger bodies up to its own limits; revisit upload cap only with direct-to-S3 presigned URLs if larger files are needed). |
| Real AWS measurements | The templates have **not** been deployed to a real AWS account yet; DynamoDB RCU/WCU, WAF region deployment details and end-to-end timings still need measurement on a customer AWS account once one is provided. |

If you are adopting umlaut today, SQLite self-hosting (or local Docker on LocalStack) is the path that runs end to end without unverified cloud steps. AWS deployment is an active milestone, not a finished turnkey release.
