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

Daily page building, field rules, rich-text tables and embeds, title search, translations, approval before
publication, scheduled publication, change webhooks and public media in the snapshot are built. DynamoDB, S3 and
browser tests run in CI. A local version runs in containers on LocalStack. What comes next, in order:

1. **Smaller integrity items.** A public lookup by slug, deleting through the API compared with the panel's trash,
   and clearer errors for nested fields.
2. **First real site on AWS.** With an owner AWS account: deploy, publish a real page built by an editor through
   approval, including menus and locales, and verify visitors hit only static S3/CloudFront objects. The templates
   have not run on a real account yet.

The details and the working order are in the
[roadmap for contributors](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/roadmap.md).

## Not in scope

umlaut does not render public pages or ship a site theme. Consumers render their own pages from the published
snapshots or the API.

Not planned under ADR 0051: GraphQL (ADR 0034 is superseded in part), full-text search over records (ADR 0036 is
superseded in part), and arbitrary filtering of records. Lists use declared access patterns instead.
