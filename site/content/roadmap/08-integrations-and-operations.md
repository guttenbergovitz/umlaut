---
title: "Integrations and operations"
description: "12 of 20 done."
weight: 80
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Storage backends: SQLite (default local) and DynamoDB (AWS-first serverless, ADR 0051)
- [x] Optional object storage for media (S3)
- [ ] Deployable AWS serverless runtime (Lambda/IaC) wiring DynamoDB, S3 media, and snapshot publishing (templates written, never deployed)
- [x] Move in-memory OIDC flow state and sign-in rate limits out of process RAM for multi-instance Lambda
- [ ] Measure DynamoDB RCU/WCU on real AWS before adding any in-memory TTL cache (ADR 0052, ADR 0053)
- [ ] Optional Git-backed content layer
- [ ] Backup and restore
- [ ] Single executable; standalone default deployment; container image
- [ ] Configuration through environment variables, with safe defaults
- [x] Outbound e-mail
- [ ] Measured performance targets
- [x] Health endpoint
- [x] Documentation site with decision records
- [x] Second factor (TOTP) for administrators: enrol, verify, recovery codes
- [x] Sign-in through an external OpenID Connect provider, mapped to local roles
- [x] Public forms declared in a file, validated, with an inbox, CSV export and e-mail notification (ADR 0059)
- [ ] Webhook on a form submission
- [x] Change-notification webhooks on public-change events only (ADR 0074): config YAML with JSON Schema (`contracts/webhooks.schema.json`), HMAC `X-Umlaut-Signature` and monotonic `version`, SQS handoff before HTTP return and separate non-LWA worker Lambda with DLQ on AWS, bounded in-process worker pool locally, 100-row redacted history at `/admin/webhooks` (no URLs/bodies/secrets, no replay).
- [x] Public media on the static snapshot plane (ADR 0069): published preset WebP variants and originals materialised into versioned `media/<id>/<version>/...` keys in the public snapshot bucket/dir, `assets` map in record JSON (JSON Schema + golden), public URLs in rich-text `html` (`WithMediaURL`) and `UMLAUT_SNAPSHOT_PUBLIC_URL` base URL config; unpublished/trashed media never published publicly, superseded versions cleaned on full `media` sync
- [x] Lambda edge protection, Secrets Manager and SES v2 mail (ADR 0072): CloudFront + WAF in front of Function URL with origin secret check (403 for direct calls), secrets in Secrets Manager with dynamic references, OIDC env wired in template, public forms opt-in on Lambda (`EnablePublicForms` + `FormsOrigins`), SES v2 mailer selected by `UMLAUT_SES_REGION`; `lambda.yaml` passes `cfn-lint` 1.64.0 (templates not yet deployed to a real AWS account)
