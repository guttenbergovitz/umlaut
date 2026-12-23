---
title: "umlaut documentation"
description: "A calm, AWS-first headless CMS written in Go. Model content in YAML, edit in a browser, and publish static files that cost next to nothing to serve."
---

Most landing pages, campaign microsites, and small brand sites do not need an application server sitting
between every visitor and a paragraph of text. They need content that editors can update with confidence,
a reliable publish step, and pages that load briskly without anyone waking up to patch a plugin.

**umlaut** is a headless content management system written in Go that separates editing from delivery.
You define your content model in YAML, checked into git and reviewed like any other piece of code.
Editors work in a server-rendered admin panel with drafts, revisions, and role-based permissions. Whenever
a record is published, umlaut writes a clean static copy — JSON objects, a per-type index, and a manifest —
to a local directory or an Amazon S3 bucket. Your static site generator (Hugo, Eleventy, Astro, or a tool
of your own) turns those files into HTML. Visitors never touch umlaut itself, so there is no CMS runtime
or database on the public path to scale, secure, or keep warm.

## Why it is built this way

- **Two planes, one clear boundary.** The *public plane* is pure static files served from S3 behind
  CloudFront. The *editor plane* — the REST API and the admin panel — runs only when someone edits,
  protected by OpenID Connect single sign-on, optional TOTP two-factor authentication, and CSRF controls.
- **Predictable cost by design.** Rather than supporting ad-hoc filters, free-form sorting, and full-text
  search that turn into unbounded scans on DynamoDB, collections declare up to three *access patterns*
  up front ([ADR 0052](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0052-declared-access-patterns.md)).
  Every list read maps directly to an index and uses cursor paging. Real AWS read/write unit measurements
  are on the roadmap before any caching layer is considered
  ([ADR 0053](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0053-scope-trim-and-no-embedded-bbolt-cache.md)).
- **Simple to run locally and on your own hardware.** umlaut compiles to a single Go binary with SQLite
  built in (no cgo required). On AWS, the DynamoDB and S3 backends already pass the shared contract tests
  against LocalStack while the deployable Lambda setup is being finished.
- **Contract-first and reviewable.** The YAML schema and the OpenAPI 3.1 contract are the sources of truth.
  The server validates records strictly on every write and refuses breaking schema changes on start-up
  unless you explicitly accept them.

## What each role gets

| Role | Everyday friction | What umlaut gives you |
| --- | --- | --- |
| Owner or manager | Hosting bills and patching chores multiply with every microsite. | Static public output that scales effortlessly, and one installation per AWS account. |
| Developer | Ad-hoc database tables and fragile, undocumented content APIs. | A reviewed YAML model, versioned `/api/v1` REST endpoints, RFC 9457 errors, and an OpenAPI 3.1 contract. |
| Editor | Every copy tweak waits on a deploy or risks breaking the live page. | Draft/live separation, revision history with restore, ETag conflict checks, and a calm browser workspace. |
| Operator | Heavy runtime dependencies, sidecar services, and tangled backups. | One binary and a single SQLite file locally; managed S3 and DynamoDB on AWS with no embedded cache to drift. |

## Deliberately focused

umlaut does not render public pages, host a plugin marketplace, or operate as a multi-tenant SaaS. It also
intentionally omits GraphQL, full-text search, PostgreSQL/MariaDB backends, legacy public HTML routes, and
an embedded `bbolt` cache. Each exclusion keeps the architecture honest, the attack surface small, and the
operating cost easy to reason about.

Start with [Is umlaut for you?](getting-started/is-it-for-you/) for a quick fit check, read the
[introduction](getting-started/introduction/) for the fuller picture, or head straight to
[install](getting-started/install/). The [roadmap](roadmap/) tracks what works today and what comes next.
