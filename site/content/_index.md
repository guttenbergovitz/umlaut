---
title: "umlaut documentation"
description: "Headless content management in Go. Define content in YAML, edit it in an admin panel, and publish a static copy that costs next to nothing to serve."
---

Most small sites don't need a server. They need content that editors can change, a way to publish it, and
pages that load fast and stay up without anyone patching a plugin at 3am.

umlaut is a headless content management system. You describe your content types in YAML. Editors work in
an admin panel. When a record is published, umlaut writes a static copy of it: JSON objects in a directory
or an S3 bucket. A static site generator, or any other static tool, builds your pages from that copy. Visitors
never reach umlaut, so there is no application server on the public path to run, scale or patch.

## Why it is built this way

- **Cheap to serve.** The public site is files. Hosting them costs what static hosting costs. The editor runs
  only while someone edits. The AWS design uses pay-per-request storage, so you pay for what is used. We have
  not yet measured the bill on AWS; the first measurements are on the roadmap.
- **Simple to deploy.** One Go binary. SQLite in a single file for a server you run yourself. On AWS, the same
  binary with DynamoDB and S3 is the target, and it is being built now.
- **Content as a reviewed file.** The content model is YAML. It lives in git, is reviewed like code, and the
  server refuses breaking changes unless you accept them on purpose.
- **Pairs with static site generators.** Build your pages with Hugo, Eleventy, Astro or anything that reads
  files. `examples/static-site` in the repository shows the shape of it.

## Who it is for

| Role | The problem | What umlaut gives you |
|---|---|---|
| Owner or manager | Hosting and plugin bills grow with every site, and each one needs patching. | Static output that is cheap to serve, and one editor for many sites. |
| Developer | Content lives in ad-hoc tables, and every site relearns the same editorial workflow. | A YAML model, a versioned REST API, and an OpenAPI contract. |
| Editor | Changes need a deploy, or a theme nobody understands. | Drafts, publish, unpublish, revision history and restore in the admin panel. |
| Operator | Backups and upgrades are a project of their own. | A SQLite file to back up, or managed AWS services. |

## What it leaves out

umlaut does not render your pages, does not offer plugins, and does not run as a hosted service. It does not
ship GraphQL or full-text search. Lists read through declared access patterns, not free-form filters. These are
deliberate: each one is a cost that most small sites never need.

Read [Is umlaut for you?](getting-started/is-it-for-you/) for a short check, or the
[introduction](getting-started/introduction/) for the longer version. When you are ready, go to
[install](getting-started/install/). The [roadmap](roadmap/) shows what is built and what is next.
