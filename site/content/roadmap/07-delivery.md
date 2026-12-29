---
title: "Delivery"
description: "6 of 11 done."
weight: 70
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] REST API: lists, reads, writes and publish
- [ ] Published OpenAPI 3.1 description, with generated client types
- [ ] Relation expansion in REST
- [x] Errors in the problem-detail format (RFC 9457) with field paths
- [ ] Sane API defaults and RFC 3339 timestamps everywhere
- [x] Declared access patterns for list reads, replacing free filter and sort (ADR 0052)
- [x] JSON Merge Patch partial updates via `PATCH /api/v1/{type}/{id}` (RFC 7396, ADR 0076; full-replacement `PUT` deprecated during the ADR 0022 window)
- [ ] Public content queries with a shared typed interface
- [ ] Query public content by inverse reference
- [x] Public lookup by slug: `GET /api/v1/{type}/by-slug/{slug}`, with the old slug found until the next publish (ADR 0038)
- [x] Static `llms.txt` and Markdown output generated with the public snapshot
