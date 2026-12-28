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

- Breaking model changes refuse start (`--accept-schema-change` overrides after you check the data). **The schema gate currently runs on SQLite `--db` only**; on DynamoDB it is not implemented (Proposed ADR 0071).
- Back up the SQLite file consistently (for example with SQLite's online backup API or by stopping the writer process before copying the file) together with `UMLAUT_MEDIA_PATH`. Revisions and uploads are part of the same dataset.
- `umlaut admin reset-password --db …` and `umlaut admin set-email --db …` **work only with SQLite `--db`**. On a DynamoDB installation use the panel and REST user management instead.

## 2. AWS serverless (ADR 0051)

The intended production topology has two separate public surfaces:

- **Public site (static):** HTML built by your external SSG from snapshots and media, served from S3 + CloudFront. Visitors never invoke CMS code or DynamoDB.
- **Editor plane (on demand):** the umlaut binary running on AWS Lambda behind a function URL, using DynamoDB for records, identity, forms submissions and shared sign-in state (ADR 0054), S3 for media originals and snapshot objects, and SES/SMTP for mail.

### What exists today

All templates and code below are in the repository and pass `cfn-lint` / local verification, **but have never been deployed to a real AWS account**:

- [`deploy/public-snapshot.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/public-snapshot.yaml) — private S3 snapshot bucket, CloudFront with Origin Access Control, and a least-privilege writer policy.
- [`deploy/lambda.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/lambda.yaml) — Lambda function (`provided.al2023`, arm64) behind a public Function URL using the public Lambda Web Adapter layer, DynamoDB identity table with TTL enabled, private media S3 bucket, IAM role and parameters.
- [`deploy/run.sh`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/run.sh) and `task build:lambda` — package the binary and YAML files for Lambda. `task demo:up` exercises the application on LocalStack with S3, DynamoDB and SMTP.

Deployment commands and parameter details are maintained in
[`deploy/README.md`](https://github.com/guttenbergovitz/umlaut/blob/main/deploy/README.md). The short version is:

1. Deploy `public-snapshot.yaml` (`aws cloudformation deploy`).
2. Build the function with `task build:lambda SCHEMA=… FORMS=… PRESETS=…` and package/upload it with `aws cloudformation package`.
3. Deploy `deploy/dist/packaged.yaml` with `AdminUsername`, `AdminPassword`, `SnapshotBucket` and `SnapshotWriterPolicyArn`.
4. Create DynamoDB tables (currently documented via running `serve --dynamodb-ensure-tables` once from a machine with table-creation permissions) and, after model changes, reconcile public copy and slug claims.

### Known limitations of the AWS templates today — do not skip this list

Before putting real editors or a production domain on these templates, know what is still open:

| Area | Current state on `deploy/` | Planned change (status) |
| --- | --- | --- |
| Public images and files | Snapshot writes JSON/Markdown only. `/media/...` URLs are served dynamically by Lambda from private S3 originals with local `/tmp` derivative cache. Public visitors using those URLs would invoke Lambda and the CMS. | Publish media onto public S3/CloudFront: [Proposed ADR 0069](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0069-public-media-on-the-static-snapshot-plane.md). |
| Edge protection (WAF) | Function URL has `AuthType: NONE` and is reachable directly from the internet; no WAF or CloudFront in front of the admin URL (AWS WAF does not attach to Function URLs directly). | CloudFront + WAF in front of the Function URL with origin-secret checks, noting WAF's fixed monthly fee: [Proposed ADR 0072](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0072-lambda-edge-secrets-forms-and-mail.md). |
| OIDC configuration | The function template does not pass `UMLAUT_OIDC_*` environment variables; you must add them manually for SSO (local password login is the default). | Wire OIDC variables and Secrets Manager references in the template: Proposed ADR 0072. |
| Secrets | Admin password, SMTP URL (with password), TOTP key and tokens are passed as plain `NoEcho` CloudFormation parameters into Lambda environment variables. | Secrets Manager references: Proposed ADR 0072. |
| Schema gate & tables | Breaking-change schema gate does not run on DynamoDB. New collection tables and GSIs are provisioned manually/by hand, outside CloudFormation. | DynamoDB gate and explicit CLI/IaC provisioning: [Proposed ADR 0071](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0071-dynamodb-schema-gate-and-provisioning.md). |
| Publish fan-out | Every publish synchronously rewrites the entire type's snapshot objects in S3 **inside the global write lock** (60 s lease, 30 s Lambda timeout). Partial S3 failure returns an error after the DB commit. | Incremental delta sync outside the lock with dirty markers: [Proposed ADR 0070](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0070-incremental-snapshot-synchronisation.md). |
| Password reset mail | Sent in a goroutine after the HTTP response; Lambda can freeze the instance before the mail is sent. | Send before response via SES API (or queue): Proposed ADR 0072. |
| Slug claim atomicity | On DynamoDB slug claims are written before the record update with best-effort rollback on failure. | Single conditional transaction: scheduled early on the contributor roadmap. |
| Upload size | Function URL request limit caps uploads at 4 MiB (`UMLAUT_MEDIA_MAX_BYTES` is set accordingly in the template). | Larger uploads would need direct-to-S3 presigned URLs (own ADR if required). |
| Public forms on Lambda | Forms run inside the editor Lambda (ADR 0059), so form submissions hit the editor Function URL and require `FormsOrigins`. | Explicit forms boundary at the edge: Proposed ADR 0072. |
| Cost evidence | DynamoDB RCU/WCU and per-publish latency have **not** been measured on real AWS. | Measurement milestone once an owner AWS account is provided (roadmap). |

If you are adopting umlaut today, SQLite self-hosting (or local Docker on LocalStack) is the path that runs end to end without unverified cloud steps. AWS deployment is an active milestone, not a finished turnkey release.
