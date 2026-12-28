---
title: "Introduction"
description: "What umlaut is, why its two-plane architecture matters, and what it deliberately leaves out."
weight: 1
---

**umlaut** is a headless content management system written in Go. You describe your content types in a YAML file, editors build pages and manage drafts and media in a server-rendered admin panel, and your external static site generator (Astro, Hugo, Eleventy or another) consumes published output to produce HTML. Locally, umlaut runs as a single binary backed by SQLite. On AWS, it is designed around static delivery from S3 and CloudFront with an on-demand editor plane backed by DynamoDB and Lambda ([ADR 0051](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0051-aws-first-serverless-positioning.md)).

It is headless by conviction, not by omission. Most of the operational weight and security exposure in a traditional content site lives in the layers umlaut leaves out: page themes, plugins, dynamic rendering per visitor, and always-on database connections serving anonymous readers.

## The problem it solves

Teams often maintain dozens of smaller web properties — product landing pages, seasonal campaigns, documentation microsites and regional brand sites. Giving each one a full server-rendered CMS means paying for compute, databases, plugin updates and incident response around the clock, even though ninety-nine per cent of requests simply read content that rarely changes.

umlaut flips that arrangement:

1. **Editing happens on the editor plane.** Authenticated users sign in (local credentials with optional TOTP, or OpenID Connect SSO), edit drafts that never touch the live copy, and publish explicitly — with approval before publication on types configured with `workflow: approval`.
2. **Publishing writes published artefacts.** When a record is published, unpublished, trashed or deleted, umlaut writes its published snapshot (`<id>.json`, `<id>.md`, `<type>/index.json`, `manifest.json` and `llms.txt`, plus locale variants) to a directory or an S3 bucket.
3. **Reading happens on the public plane.** Your external static site generator builds HTML from those snapshot files (or from REST reads during the build) and deploys static pages. Visitors receive static HTML from a CDN, with no CMS code or database serving page requests.

**One honest exception today — media files.** Snapshot files contain text, blocks and references, and published media records appear in `media/<id>.json` with metadata (`alt`, `width`, `height`, `mime`), **but the uploaded media bytes are still served dynamically by umlaut at `/media/{id}/…` URLs** (cached 1 hour). To keep media off umlaut today, copy media files into your static hosting during your site build. Publishing media directly to public S3/CloudFront is proposed in ADR 0069. Details are in [Build a site with umlaut](../../developer-guide/building-a-site/) and [Deploying umlaut](../deploying/).

## Who does what: umlaut vs your framework

- **umlaut** owns the model, validation, draft/`live` separation, revisions, approval workflow, permissions and field rules, media library, public forms, REST API, snapshot output and signed draft preview tokens.
- **Your external site project** (Astro, Hugo, Eleventy, Next static export…) owns templates, block components, rich-text styling, CSS, URL structure, build scripts and hosting of HTML. umlaut does not ship public page themes or execute your SSG build.

## How data access stays predictable

Traditional CMS APIs let callers filter on any field, sort in any order, and run substring searches. Convenient on a small SQL table, this hides an open-ended bill on serverless storage.

Under [ADR 0052](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0052-declared-access-patterns.md), every collection declares up to three *access patterns* in its YAML model (plus the implicit `all` pattern ordered by ID). Each pattern maps to an index (expression indexes in SQLite, global secondary indexes in DynamoDB), pages use cursors rather than offsets, and undeclared queries are refused with `400` instead of scanning tables. In the panel, finding records by title works in the browser from titles the user may read (up to 5,000 per type; ADR 0063) — it is not public full-text search.

## What it deliberately leaves out

Saying *no* clearly keeps the architecture honest and costs predictable ([ADR 0053](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0053-scope-trim-and-no-embedded-bbolt-cache.md)):

- No public page rendering, theme engine or visual drag-and-drop freeform canvas (editors compose structured blocks and sections in the panel).
- No plugin system and no hosted multi-tenant SaaS tier.
- No GraphQL, no full-text search over record bodies, and no arbitrary filtering/sorting beyond declared access patterns.
- No PostgreSQL or MariaDB backends, no legacy public HTML routes (`/{type}/{id}`), and no embedded `bbolt` cache.

Forms are built. Change-notification webhooks and scheduled publication are **prioritised and specified** in Proposed ADRs 0074 and 0073 (awaiting owner acceptance — they do not exist in shipped code yet).

## Current maturity (be candid with your team)

- **Ready to try and self-host with SQLite:** local editing, page building, approval, revisions, roles, TOTP/OIDC, media, localisation and forms run today and are covered by unit, contract and race-detector tests.
- **AWS-first is still a milestone, not a turnkey release:** DynamoDB and S3 backends pass shared contract suites on LocalStack, but CloudFormation templates have never run on a real AWS account, DynamoDB lacks the startup schema-change gate (which runs on SQLite only), and snapshot/media delivery on AWS has open architecture proposals (ADRs 0069–0072). Read [Deploying umlaut](../deploying/) before planning a production AWS rollout.

## Where to go next

- Checking suitability? Read [Is umlaut for you?](../is-it-for-you/) or the [roadmap](../../roadmap/).
- Five minutes hands-on: [Quick start](../quick-start/) publishes a record and builds HTML from snapshot files with umlaut stopped.
- Building a frontend: [Build a site with umlaut](../../developer-guide/building-a-site/), [content model guide](../../developer-guide/content-model/) and [API guide](../../developer-guide/api/).
