---
title: "Integrations and operations"
description: "1 of 15 done."
weight: 80
stage: "5"
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [ ] Storage backends: SQLite (default local) and DynamoDB (AWS-first serverless, ADR 0051)
- [ ] Optional object storage for media (S3)
- [ ] Deployable AWS serverless runtime (Lambda/IaC) wiring DynamoDB, S3 media, and snapshot publishing
- [ ] Move in-memory OIDC flow state and sign-in rate limits out of process RAM for multi-instance Lambda
- [ ] Measure DynamoDB RCU/WCU on real AWS before adding any in-memory TTL cache (ADR 0052, ADR 0053)
- [ ] Optional Git-backed content layer
- [ ] Backup and restore
- [ ] Single executable; standalone default deployment; container image
- [ ] Configuration through environment variables, with safe defaults
- [ ] Outbound e-mail
- [ ] Measured performance targets
- [ ] Health endpoint
- [ ] Documentation site with decision records
- [ ] Second factor (TOTP) for administrators: enrol, verify, recovery codes
- [x] Sign-in through an external OpenID Connect provider, mapped to local roles
