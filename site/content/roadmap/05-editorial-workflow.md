---
title: "Editorial workflow"
description: "19 of 20 done."
weight: 50
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Draft and published states; publish and unpublish
- [x] Changes made after publication stay as draft until published
- [x] Revision history on every write
- [x] History names who saved each version
- [x] Restore an earlier revision (recorded as a new revision)
- [x] Discard changes made after the last publication
- [x] First and last publication times on each record, as RFC 3339 timestamps
- [x] Retention limit for revisions that keeps the latest publication
- [x] Optimistic concurrency: refuse a save over a newer version
- [x] Approval step before publication
- [x] Soft delete (trash) with restore, in the panel and the API (ADR 0078)
- [ ] Retention period for the trash
- [x] Audit log of who changed what (roles, accounts, grants, field rules, tokens, failed and rate-limited sign-ins; read at GET /api/v1/audit)
- [x] Signed preview URLs so a separate frontend can show drafts
- [x] Open a draft in the consumer site from the editor (ADR 0058)
- [x] Compare revisions
- [x] Show where a record or file is used
- [x] Recent changes on the dashboard
- [x] Navigation menus managed as content (a `menu` field: one tree of links to records or addresses; ADR 0077)
- [x] Scheduled publication and expiry of a pinned draft revision with `schedule_version` (ADR 0046 domain rules, ADR 0073 execution): atomic due index in memory/SQLite/DynamoDB without Scan, repository CAS so overlapping workers apply once, expiry-wins after downtime, approval digest re-check with `failure` recorded for review, shared post-commit snapshot delta and webhook seam; EventBridge `rate(1 minute)` worker on Lambda and 5 s ticker (plus start-up run) locally, `umlaut worker schedules` CLI, Schedule page in panel and OpenAPI `PUT`/`DELETE` `/schedule`
