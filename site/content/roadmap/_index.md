---
title: "Roadmap"
description: "Feature areas and what is built today. No dates: order and status only."
weight: 35
---

The roadmap follows the AWS-first direction (ADR 0051), not full parity with the reference CMS. Each area's
status is generated from the [parity list](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/parity.md),
so the pages below match what the code does. The [status table](status/) lists every area, and the "Next up"
section there gives the first open items of each. The order in which we pick work is maintained by hand in
the [roadmap for contributors](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/roadmap.md).

A feature is **Done** when it works with tests. It is **Decided** when an accepted ADR settles how it works but
the code does not exist yet. It is **Open** otherwise.

## Order of work

Daily page building, field rules, rich-text tables and embeds, title search, translations and approval before
publication are built. A local version runs in containers on LocalStack. What comes next, in order:

1. **Integrity and CI gates.** Pin revisions on Publish/Discard/Restore in the panel, transactional slug claims
   on DynamoDB, align ADR 0040 with REST updates, run LocalStack and Playwright suites in CI.
2. **Editor publishing priorities (after owner accepts ADRs 0074 and 0073).** Change-notification webhooks to
   configured external receivers on published changes only (no draft-save spam), and scheduling an entry to
   publish at a specific UTC time (pinned reviewed revision, expiry support, external schedule trigger on Lambda).
3. **Public-plane architecture and snapshot contract.** Owner decisions on ADRs 0069–0072 (public media on
   S3/CloudFront, incremental snapshot sync outside the write lock, DynamoDB schema gate and CLI provisioning,
   WAF/secrets/OIDC/mail on Lambda) and ADR 0075 (versioned snapshot schema in `contracts/` and rendered rich-text
   `html` map alongside JSON). External static site frameworks own page templates and builds.
4. **First real site on AWS.** With an owner AWS account: deploy, publish a real page built by an editor through
   approval, including menus and locales, and verify visitors hit only static S3/CloudFront objects.

The details and the working order are in the
[roadmap for contributors](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/roadmap.md).

## Not in scope

umlaut does not render public pages or ship a site theme. Consumers render their own pages from the published
snapshots or the API.

Not planned under ADR 0051: GraphQL (ADR 0034 is superseded in part), full-text search over records (ADR 0036 is
superseded in part), and arbitrary filtering of records. Lists use declared access patterns instead.
