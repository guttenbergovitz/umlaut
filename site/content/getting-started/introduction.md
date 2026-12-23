---
title: "Introduction"
description: "What umlaut is, why its two-plane architecture matters, and what it deliberately leaves out."
weight: 1
---

**umlaut** is a headless content management system written in Go. You describe your content types in a YAML
file, editors manage drafts and media in a server-rendered admin panel, and your frontend or static site
generator consumes the published output. Locally, the entire system runs as a single binary backed by
SQLite. On AWS, it is designed around static delivery from S3 and CloudFront, with an on-demand editor
plane backed by DynamoDB ([ADR 0051](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0051-aws-first-serverless-positioning.md)).

It is headless by conviction, not by omission. Most of the operational weight and security exposure in a
traditional content site lives in the layers umlaut leaves out: themes, plugins, dynamic page rendering,
and always-on database connections serving anonymous readers.

## The problem it solves

Teams often maintain dozens of smaller web properties — product landing pages, seasonal campaigns,
documentation microsites, and regional brand sites. Giving each one a full server-rendered CMS means
paying for compute, databases, plugin updates, and incident response around the clock, even though ninety-nine
per cent of requests simply read content that rarely changes.

umlaut flips that arrangement on its head:

1. **Editing happens on the editor plane.** Authenticated users sign in (via local credentials with optional
   TOTP two-factor authentication, or via OpenID Connect single sign-on), edit drafts safely without touching
   live content, and publish explicitly.
2. **Publishing writes static artefacts.** When a record is published, unpublished, or deleted, umlaut
   synchronises the live view to JSON files, a per-type index, and a manifest — either in a local directory
   or in an S3 bucket.
3. **Reading happens on the public plane.** Your static site generator builds HTML from those snapshots,
   and visitors receive cached static files. No CMS code and no database sit on the public path.

## How data access stays predictable

Traditional CMS APIs let callers filter on any field, sort in any order, and run substring searches. That is
convenient on a small SQL table, but it hides an open-ended bill on serverless storage.

Under [ADR 0052](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0052-declared-access-patterns.md),
every collection declares up to three *access patterns* directly in its YAML model. Each pattern maps to an
index (expression indexes in SQLite, global secondary indexes in DynamoDB), pages use cursors rather than
offsets, and unindexed reads are refused with a clear `400` problem response instead of falling back to a
scan. Every collection also has the implicit `all` pattern, ordered by ID.

## Built for every role on the team

- **Owners and managers** avoid paying for idle servers and reduce public attack surface to static hosting,
  with one installation per AWS account so data and billing remain cleanly isolated.
- **Developers** work from a contract-first YAML model, a versioned `/api/v1` REST API with RFC 9457
  problem details, OpenAPI 3.1 validation, and an example static site builder (`examples/static-site`).
- **Editors** get draft/live separation ([ADR 0050](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0050-published-snapshot.md)),
  revision history with one-click restore, conflict detection via `ETag` / `If-Match`, non-destructive image
  cropping, and focal points — all in a plain browser with no extensions required.
- **Operators** get one binary and a single SQLite file locally, plus DynamoDB and S3 stores verified
  against LocalStack as the AWS serverless deployment layer matures.

## What it deliberately leaves out

Saying *no* clearly keeps the codebase readable and the operating model predictable
([ADR 0053](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0053-scope-trim-and-no-embedded-bbolt-cache.md)):

- No page rendering, theme engine, or visual drag-and-drop builder.
- No plugin system and no hosted multi-tenant SaaS tier.
- No GraphQL, no full-text search, and no free-form filtering or sorting.
- No PostgreSQL or MariaDB backends, no legacy public HTML routes, and no embedded `bbolt` cache.

Features such as forms with public submissions, webhooks, scheduled publication, and MCP tooling are kept
as *conditional* items: each belongs in an appropriate serverless boundary (such as a separate micro-Lambda,
EventBridge/SQS, or EventBridge Scheduler) and requires its own ADR before implementation.

## Where to go next

- Checking suitability? Read [Is umlaut for you?](../is-it-for-you/) or inspect the [roadmap](../../roadmap/).
- Editing content? Start with the [admin panel guide](../../user-guide/admin-panel/).
- Building with umlaut? Read the [content model guide](../../developer-guide/content-model/), the
  [API guide](../../developer-guide/api/), then [install](../install/) and the [quick start](../quick-start/).
