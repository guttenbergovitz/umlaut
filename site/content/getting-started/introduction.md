---
title: "Introduction"
description: "What umlaut is, the problem it solves for each role, and what it deliberately leaves out."
weight: 1
---

umlaut is a headless content management system written in Go. You describe your content in a YAML file. Editors
change it in an admin panel. Your application, or a static site generator, reads it. The server ships as one
binary and stores content in SQLite by default.

It is headless on purpose. It stores and serves content and does not render your pages. Most of the cost and
most of the risk in a content site sits in the parts umlaut leaves out: the theme, the plugins, the page server.

## The problem

Many teams run a lot of small sites: landing pages, campaign microsites, brand sites with a few dozen pages. Each
one usually gets a full CMS with a database, a plugin layer and a server that has to stay patched and scaled, even
when most visitors only read static pages. The bill and the attack surface grow with the number of sites, not with
the number of visitors.

umlaut takes the other side of that trade. Editing needs a server, but only while someone is editing. Publishing
writes a static copy. Reading needs no server at all.

## What it does for each role

- **Owners and managers** get static output that costs little to host, and one editor for many sites.
- **Developers** get a content model in a file they can review, a versioned REST API with an OpenAPI contract,
  and a static copy they can build from with the tool they already use.
- **Editors** get drafts, publish and unpublish, a revision history with restore, and media uploads, without
  installing anything into their browser.
- **Operators** get one binary and one SQLite file to back up. On AWS the same binary uses DynamoDB and S3, which
  is in progress.

## What it leaves out

- It does not render pages, and it has no theme or visual page builder.
- It has no plugin system.
- It is not a hosted service. You run it, or you run it on your AWS account.
- It has no GraphQL and no full-text search. Lists read through declared access patterns, so every read is
  one that was planned.

## Where to start

Owners and managers can stop at the table above and the [roadmap](../../roadmap/). Editors can read the
[admin panel guide](../../user-guide/admin-panel/). Developers should read [content model](../../developer-guide/content-model/)
and the [API guide](../../developer-guide/api/), then [install](../install/) and the [quick start](../quick-start/).
