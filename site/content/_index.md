---
title: "umlaut documentation"
description: "A calm, AWS-first headless CMS written in Go. Model content in YAML, edit in a browser, and hand published data to your static site generator."
---

Most landing pages, campaign microsites and small brand sites do not need an application server sitting
between every visitor and a paragraph of text. They need content that editors can update with confidence,
a reliable publish step, and pages that load briskly without anyone waking up to patch a plugin.

**umlaut** is a headless content management system written in Go that separates editing from delivery.
You define your content model in YAML, checked into git and reviewed like code. Editors work in a
server-rendered admin panel with page sections and blocks, drafts, revisions, approval before publication
and role-based permissions. Published content is written as snapshot files (JSON, Markdown and a manifest)
to a local directory or an Amazon S3 bucket, and is also readable through a versioned REST API. Your static
site generator (Astro, Hugo, Eleventy, or any other tool) builds HTML and serves it from static hosting.
Snapshots are static; today public media files under `/media/...` are still served by the running umlaut
server, with media on the public S3 plane proposed in ADR 0069.

## Why it is built this way

- **Two planes, one clear boundary.** The *public plane* is HTML and static files built and hosted by your
  frontend project. The *editor plane* — the REST API and the admin panel — runs only when someone edits,
  with OpenID Connect sign-on, optional TOTP two-factor authentication and CSRF controls.
- **Predictable cost by design.** Rather than supporting arbitrary filters, free-form sorting and full-text
  search that turn into unbounded scans on DynamoDB, collections declare *access patterns* up front
  ([ADR 0052](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0052-declared-access-patterns.md)).
  Every list read maps to an index and uses cursor paging.
- **Simple to run locally and on your own hardware.** umlaut compiles to a single Go binary with SQLite
  (no cgo required). On AWS, the DynamoDB and S3 backends pass shared contract tests against LocalStack;
  the Lambda deployment templates have never yet been run against a real AWS account.
- **Contract-first and reviewable.** The OpenAPI contract and field schemas are checked by tests. On SQLite
  (`--db`), breaking schema changes stop the server on startup unless `--accept-schema-change` is given.

## What each role gets

| Role | Everyday friction | What umlaut gives you |
| --- | --- | --- |
| Owner or manager | Hosting bills and patching chores multiply with every microsite. | Static public HTML hosted cheaply, one installation per AWS account. |
| Developer | Ad-hoc database tables and undocumented content APIs. | A reviewed YAML model, snapshot files and a versioned `/api/v1` REST API with an OpenAPI 3.1 contract and RFC 9457 errors. |
| Editor | Copy tweaks wait on a deploy or risk breaking the live page. | Page building with blocks and sections, approval workflow, draft/live separation, revision restore and title search. |
| Operator | Heavy runtime dependencies and tangled backups. | One binary and one SQLite file locally; DynamoDB and S3 on AWS without an embedded cache. |

## Deliberately focused

umlaut does not render public pages, supply page themes, run your SSG build, or operate as a multi-tenant
SaaS. It intentionally omits GraphQL, full-text search, arbitrary filtering, PostgreSQL/MariaDB backends
and an embedded `bbolt` cache. Scheduling and change webhooks are prioritised and specified in Proposed
ADRs 0073 and 0074, awaiting owner acceptance.

Start with [Is umlaut for you?](getting-started/is-it-for-you/) or [Quick start](getting-started/quick-start/).
Building an Astro, Hugo or custom frontend? Go straight to
[Build a site with umlaut](developer-guide/building-a-site/) and [Deploying umlaut](getting-started/deploying/).
