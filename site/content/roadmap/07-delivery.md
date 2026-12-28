---
title: "Delivery"
description: "4 of 11 done."
weight: 70
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] REST API: lists, reads, writes and publish
- [ ] Published OpenAPI 3.1 description, with generated client types
- [ ] Relation expansion in REST
- [x] Errors in the problem-detail format (RFC 9457) with field paths
- [ ] Sane API defaults and RFC 3339 timestamps everywhere
- [x] Declared access patterns for list reads, replacing free filter and sort (ADR 0052)
- [ ] JSON Merge Patch partial updates (ADR 0040/0049; `PUT` is full replacement today, `If-Match` publish and field visibility rules exist)
- [ ] Public content queries with a shared typed interface
- [ ] Query public content by inverse reference
- [ ] Public lookup by slug: `GET /api/v1/{type}/by-slug/{slug}` (ADR 0038; slug uniqueness and claims exist)
- [x] Static `llms.txt` and Markdown output generated with the public snapshot
