---
title: "umlaut documentation"
description: "Install umlaut, model your content, edit it in the admin panel and read it through the API."
---

umlaut is a headless content management system. You define content types in YAML, the server stores records, and two surfaces use them: a REST API for programs, and an admin panel for editors.

## Who it is for

umlaut is built for teams that run many landing pages, campaign microsites and small brand sites on AWS.
The public site is static files: consumers build their pages from the published snapshots umlaut writes,
and visitors never reach the CMS. The editor runs only when someone edits (ADR 0051).

Teams without a cloud account run the same binary with SQLite on their own server.

It is deliberately smaller than a general CMS. GraphQL, full-text search and arbitrary filtering of records
are not planned. Lists use declared access patterns. See the [roadmap](roadmap/) for what is built and what is next.
