---
title: "Integrations and operations"
description: "9 of 17 done."
weight: 80
stage: "5"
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
