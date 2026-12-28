---
title: "Is umlaut for you?"
description: "A candid, quick check to help you decide whether umlaut matches your architecture and editorial workflow."
weight: 2
---

Choosing a CMS is mostly about choosing which problems you are happy to live with. umlaut suits teams that maintain landing pages, microsites and focused brand sites, want public pages to be static files, and prefer a small, legible Go codebase over a sprawling platform. This page helps you decide in two minutes.

## umlaut is a strong fit when

- You want content types defined in YAML and reviewed in pull requests. (On **SQLite `--db`** a startup schema gate also blocks breaking model edits unless explicitly accepted.)
- Your public pages are built as static files by an external tool — Astro, Hugo, Eleventy or your own generator — with your own components and CSS.
- You plan to run on AWS (one isolated installation per AWS account, paying for storage and requests rather than idle servers) **or** self-host a small Go binary with SQLite today. Note that the AWS Lambda/CloudFormation setup is still pre-first-live-deployment (see [Deploying umlaut](../deploying/)).
- You need a solid editorial surface: page building with blocks, groups and named sections; tabs; drafts separate from live; revision history with diff and restore; conflict-checked saves; approval before publication; role and field-level permissions; media focal point and non-destructive crop; translations; OpenID Connect SSO with TOTP option; password reset by e-mail; and public forms with an inbox and CSV export.

## umlaut deliberately does not

- Render your public HTML pages, supply themes, or give editors a freeform drag-and-drop visual canvas (editors compose structured blocks and sections, and your framework renders them).
- Run as a managed SaaS product — you run it yourself or inside your own AWS account.
- Offer plugins, GraphQL, full-text search across record bodies, or arbitrary `filter`/`sort` queries across collections.
- Maintain PostgreSQL or MariaDB backends, or embed `bbolt` as a local cache in front of DynamoDB.

## Choose another tool if

- You want a fully managed SaaS where you never touch hosting, deployments or IAM.
- Editors expect visual drag-and-drop layout of the page canvas inside the CMS, or must edit JSON/schema models in a web UI.
- You need full-text search across every field, or GraphQL, out of the box.
- You need public images served from static S3/CloudFront **without any umlaut server** *today* without copying media in your own build step (media is served by umlaut at `/media/...` today; static public media publishing is Proposed ADR 0069).
- You need scheduled publication or change-notification webhooks **in production today**. Both are now high-priority items with written proposals — ADR 0073 for scheduling and ADR 0074 for change webhooks — but they are Proposed ADRs and not built or accepted yet.
- You require a DynamoDB-only deployment with enforced startup breaking-schema gating today (that gate currently runs on SQLite only; DynamoDB gating is Proposed ADR 0071).
- Your OpenID Connect provider cannot supply verified e-mail addresses (umlaut links SSO accounts by verified address only).

If umlaut sounds like the trade-off you want, continue to [Quick start](../quick-start/) and [Build a site with umlaut](../../developer-guide/building-a-site/).
