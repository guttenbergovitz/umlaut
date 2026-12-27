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

Daily editing is done: images in rich text, upload from the record form, translations, preview in the consumer
site, revision comparison, where-used, password reset and forms. A local version runs in containers. What
comes next:

1. **Page building, the rest.** Single groups, tabs and hidden fields inside sections. Sections with pictures
   and ordered lists of records are done.
2. **Editorial process.** Approval, scheduling, navigation menus, recent changes.
3. **AWS.** Deploy the written templates to a real account and measure.

The details and the working order are in the
[roadmap for contributors](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/product/roadmap.md).

## Not in scope

umlaut does not render public pages or ship a site theme. Consumers render their own pages from the published
snapshots or the API.

Not planned under ADR 0051: GraphQL (ADR 0034 is superseded in part), full-text search over records (ADR 0036 is
superseded in part), and arbitrary filtering of records. Lists use declared access patterns instead.
