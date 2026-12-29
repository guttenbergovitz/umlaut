# Deploying to AWS

Two CloudFormation stacks: the public snapshot plane (`deploy/public-snapshot.yaml`) and the admin plane
(`deploy/lambda.yaml`, topology of ADR 0051/0054, hardened per ADR 0072). **Neither stack has been deployed
to a real AWS account yet** — they pass `cfn-lint` and LocalStack tests, and AWS runtime behaviour still
needs first-account verification (milestone tracked in `documentation/product/roadmap.md`).

## Fixed monthly cost: AWS WAF

The admin stack includes an **AWS WAF WebACL** (`WafWebACL`) attached to an admin **CloudFront** distribution
in front of the Lambda Function URL (ADR 0072 Option A, accepted by the owner). This has a **non-zero fixed
monthly cost**: WebACL base fee on the order of **~$5/month** plus per-rule and per-request charges. Idle
cost is therefore no longer zero-cent. Because the WebACL has `Scope: CLOUDFRONT` (a global resource that
AWS WAFv2 manages through `us-east-1` APIs), deploy the `lambda.yaml` stack (or the part of it creating
`WafWebACL`) in a setup that allows CloudFront-scope WAFv2 WebACL creation — the simplest default is
deploying this admin stack in **`us-east-1`**.

## Deploy order

```sh
# 1. Public path: private S3 bucket for snapshots and media variants + CloudFront with OAC.
aws cloudformation deploy --template-file deploy/public-snapshot.yaml --stack-name umlaut-public --region us-east-1
aws cloudformation describe-stacks --stack-name umlaut-public --region us-east-1 --query 'Stacks[0].Outputs'

# 2. Provision DynamoDB tables/GSIs and the schema baseline from CI / release credentials (non-HTTP CLI).
#    The deploy principal needs DynamoDB CreateTable/UpdateTable/DescribeTable rights; the runtime
#    Lambda roles intentionally have NO table-management permissions.
go run ./cmd/umlaut schema apply --schema path/to/content-types.yaml --dynamodb-prefix umlaut

# 3. Build the Lambda package: server binary (umlaut) AND non-HTTP worker binary (worker), run.sh and YAML files.
#    WEBHOOKS packs webhooks.yaml into the zip.
task build:lambda SCHEMA=path/to/content-types.yaml FORMS=forms.yaml PRESETS=presets.yaml WEBHOOKS=webhooks.yaml
aws cloudformation package --template-file deploy/lambda.yaml --region us-east-1 \
  --s3-bucket YOUR_ARTEFACT_BUCKET --output-template-file deploy/dist/packaged.yaml

# 4. Deploy the admin stack. Required parameters: SnapshotBucket and SnapshotWriterPolicyArn from step 1.
#    SnapshotPublicUrl = "https://" + DistributionDomainName output of umlaut-public (for absolute media URLs).
aws cloudformation deploy --template-file deploy/dist/packaged.yaml --region us-east-1 \
  --stack-name umlaut-admin --capabilities CAPABILITY_IAM --parameter-overrides \
  SnapshotBucket=... SnapshotWriterPolicyArn=... SnapshotPublicUrl=https://d123.cloudfront.net \
  AdminUsername=admin AdminPassword=... SmtpFrom=mailer@example.org SesRegion=us-east-1

# 5. Rebuild public snapshot and slug claims once (under the installation write lock):
go run ./cmd/umlaut schema reconcile --schema path/to/content-types.yaml --dynamodb-prefix umlaut \
  --snapshot-s3 umlaut-snapshot-bucket-name

# 6. Point public-facing URLs at the editor CloudFront domain (AdminUrl output is https://<domain>/admin/):
#    redeploy with PublicBaseUrl=https://<domain> (password reset links) and OidcRedirectUrl=https://<domain>/admin/sso/callback.
```

`deploy/lambda.yaml` uses `Code: dist/lambda` for both `Function` and `WorkerFunction`, which is resolved by
`aws cloudformation package` (expected `cfn-lint` `W3002` notice). `task build:lambda` builds both the HTTP
server (`umlaut`, run via `run.sh` and the Lambda Web Adapter layer) and the non-HTTP `worker` binary
(`Handler: worker`, run **without** the Web Adapter layer).

## Admin edge topology (ADR 0072)

- **CloudFront (`EditorDistribution`)** fronts the Function URL: `CachingDisabled` cache policy (dynamic
  panel/API responses are never cached), `AllViewer` origin request policy (forwards cookies, authorization
  headers and query strings; **known issue `umlaut-3q3`:** AWS documents `AllViewerExceptHostHeader` for
  Function URL origins, change it before the first deployment), all HTTP methods forwarded, and sends `X-Umlaut-Origin-Secret` from Secrets
  Manager via Origin Custom Headers. Stack `Outputs.AdminUrl` points at `https://<CloudFront-domain>/admin/`
  (the raw Function URL is `LambdaFunctionUrl` output only).
- **Origin verification:** `UMLAUT_ORIGIN_SECRET` is wired to the generated `OriginVerifySecret` in Secrets
  Manager. On Lambda `behindFunctionURL` rejects requests whose `X-Umlaut-Origin-Secret` header does not match
  in constant time with **403** before trusting `requestContext` headers, and strips the header on success.
  Direct Function URL calls therefore get 403 — visitors cannot bypass CloudFront and WAF. Rate limits then
  count the viewer address that CloudFront appended to `X-Forwarded-For`, not the CloudFront server address.
- **WAF (`WafWebACL`):** AWS `AWSManagedRulesCommonRuleSet` (no rule groups excluded without real-AWS
  verification) plus a rate-based IP rule (100 requests per 5-minute window, `Block`) scoped down to `POST`
  to `/admin/login`, `/api/v1/auth/token` and `/api/v1/forms/`.

## Secrets Manager and OIDC

- `OriginVerifySecret` is generated by Secrets Manager. Existing NoEcho parameter names (`AdminPassword`,
  `AdminToken`, `SmtpUrl`, `TotpKey`, `PreviewSecret`) are kept for backward compatibility during migration;
  when a parameter is non-empty (`Condition`), a `AWS::SecretsManager::Secret` resource holds it and Lambda
  `Environment` receives a **Secrets Manager dynamic reference** (`Fn::If` → `{{resolve:secretsmanager:...}}`,
  else `""`). Non-secret settings are plain environment variables.
- Anyone with `lambda:GetFunctionConfiguration` can read resolved environment variable values on Lambda —
  restrict that permission in your operator IAM roles. CloudFormation's deploy principal resolves dynamic
  references at deploy time (needs `secretsmanager:GetSecretValue` on the stack secrets).
- OIDC parameters `OidcIssuerUrl`, `OidcClientId`, `OidcClientSecret`, `OidcRedirectUrl`, `OidcAutoProvision`,
  `OidcDefaultRole` map to all six `UMLAUT_OIDC_*` env variables. Local break-glass password login remains
  available per ADR 0047 (bootstrap admin from `AdminUsername`/`AdminPassword`).

## Public forms boundary (amends ADR 0051/0053 for form POSTs only)

Marketing sites remain 100% static files on the public CloudFront. Form submissions intentionally POST to
`/api/v1/forms/...` behind the admin edge **only** when both stack parameters are set: `EnablePublicForms=true`
and a non-empty `FormsOrigins`. Otherwise public `/api/v1/forms/` routes are **not mounted on Lambda** (no
anonymous form write endpoints are exposed). Declared forms routes keep body-size limits, honeypot and the
DynamoDB per-IP submission limit, plus the WAF rate-based rule. Local non-Lambda `serve --forms` is unchanged.

## Mail (SES v2 and SMTP) and password reset

- With `SesRegion` set (`UMLAUT_SES_REGION`), mail is sent via **Amazon SES v2 HTTPS API** (port 443, IAM
  `ses:SendEmail`/`ses:SendRawEmail` scoped to `arn:...:ses:<region>:<account>:identity/*`) from `SmtpFrom`
  (`UMLAUT_SMTP_FROM` is the shared sender address for both SMTP and SES). No SMTP password secret, no VPC/NAT
  gateway needed. Without `SesRegion`, SMTP via `SmtpUrl` (`UMLAUT_SMTP_URL`) is used (local Mailpit or external
  SMTP).
- **Password reset mail (`umlaut-02c` fixed):** sent **synchronously before** the HTTP response is written
  (bounded 8 s work context), so Lambda cannot freeze with an unsent email. The response holds a minimum
  latency floor of **500 ms** with the same body for existing and unknown accounts (non-enumeration).
- **Form notification mail:** sent synchronously **after** submission persistence and **before** the response
  with a bounded 15 s timeout. A failed mail is logged, never changes the stored submission.

## Webhooks and scheduled publication on Lambda

- **Change webhooks (ADR 0074):** pack `webhooks.yaml` with `WEBHOOKS=...` and declare HMAC secrets via
  `secret_env` (matching Secrets Manager dynamic references can be added to `Environment` of **both**
  `Function` and `WorkerFunction` — keep them identical). Handoff to `WebhookQueue` is synchronous before the
  HTTP response; `WorkerFunction` consumes via SQS event source mapping with DLQ (`WebhookDLQ`).
- **Scheduled publication (ADR 0073):** `ScheduleRule` (`rate(1 minute)` EventBridge rule) invokes
  `WorkerFunction` with `{"task":"schedules"}`. Pinned revision publishes within one minute on AWS, updates
  the public snapshot with incremental deltas (and media `assets`/`html` URLs via the media provider) and
  hands off webhooks before the worker returns. Baseline schema changes on DynamoDB follow ADR 0010/0071:
  use `umlaut schema apply` / `schema reconcile` from CI; `serve --dynamodb-ensure-tables` is local/dev only.
- `--skip-startup-sync` is passed on Lambda; full reconciliation runs explicitly via `umlaut schema reconcile`
  (not on cold start).
