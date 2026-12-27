---
title: "Is umlaut for you?"
description: "A candid, quick check to help you decide whether umlaut matches your architecture and editorial workflow."
weight: 0
---

Choosing a CMS is mostly about choosing which problems you are happy to live with. umlaut suits teams
that maintain landing pages, microsites, and focused brand sites, want the public side to be static files,
and prefer a small, legible Go codebase over a sprawling platform. This page helps you decide in two
minutes.

## umlaut is a strong fit when

- You want your content types defined in YAML, reviewed in pull requests, and protected by a schema change
  gate that catches breaking edits before the server starts.
- Your public site is built as static files — with Hugo, Eleventy, Astro, or a small generator of your own —
  and you never want anonymous visitors reaching a CMS server or database.
- You run on AWS (or plan to) and like the idea of one isolated installation per AWS account, paying for
  storage and requests rather than idle servers.
- You need a reliable editorial baseline: drafts kept separate from live content, revision history, restore,
  role-based permissions with field rules, media cropping, OpenID Connect SSO, optional TOTP two-factor
  sign-in, password reset by e-mail, and public forms with an inbox.
- For local development or self-hosted installs, you appreciate shipping a single Go binary and backing up a
  single SQLite file.

## umlaut deliberately does not

- Render your public HTML, supply themes, or act as a visual page builder.
- Run as a managed SaaS product — you host it yourself or inside your own AWS account.
- Offer plugins, GraphQL, full-text search, or arbitrary `filter`/`sort` queries across collections.
- Maintain PostgreSQL or MariaDB backends, or embed `bbolt` as a local cache in front of DynamoDB.

## Choose another tool if

- You want a fully managed service where you never touch hosting, deployments, or IAM.
- Editors expect to drag and drop page layouts visually inside the CMS.
- You need full-text search across every field, or a GraphQL endpoint, out of the box today.
- Your OpenID Connect provider cannot supply verified e-mail addresses (umlaut links SSO accounts by verified
  address only, as a deliberate security boundary).
- You need outbound webhooks or scheduled publication immediately. Each is marked conditional under
  [ADR 0053](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0053-scope-trim-and-no-embedded-bbolt-cache.md)
  and requires its own ADR before implementation.

If umlaut sounds like the trade-off you want, continue to the [introduction](../introduction/) and then
[install](../install/).
