---
title: "Roadmap"
description: "The stages of the work, what each one delivers, and what is built today. No dates: order and status only."
weight: 25
---

The roadmap follows the AWS-first direction (ADR 0051), not full parity with the reference CMS. It is ordered in stages, and each area's status is
generated from the [parity list](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/parity.md),
so the pages below match what the code does. The [status table](status/) lists every area, and the "Next up"
section there gives the first open items of each.

A feature is **Done** when it works with tests. It is **Decided** when an accepted ADR settles how it works but
the code does not exist yet. It is **Open** otherwise.

## Order of work

The editorial surface comes first, then the AWS wiring
([ADR 0055](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0055-editorial-surface-before-aws-wiring.md)).
The comparison with the reference CMS is in the
[editorial surface](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/editorial-surface.md).

1. **Daily editing.** Done: images in rich text, upload from the record form, translations, preview in the
   consumer site.
2. **AWS.** Deploy the written templates and measure. A local version runs on LocalStack (`task demo:up`).
3. **Faster editing.** Revision comparison, where-used, more field types and field placement are done; recent
   changes is open.
4. **Editorial process.** Approval, scheduling and navigation menus are open. Password reset and forms are
   done.

## Not in scope

umlaut does not render public pages or ship a site theme. Consumers render their own pages from the published
snapshots or the API.

Not planned under ADR 0051: GraphQL (ADR 0034 is superseded in part), full-text search over records (ADR 0036 is
superseded in part), and arbitrary filtering of records. Lists use declared access patterns instead.
