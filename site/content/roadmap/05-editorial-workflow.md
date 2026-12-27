---
title: "Editorial workflow"
description: "15 of 19 done."
weight: 50
stage: "2"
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
- [ ] Approval step before publication
- [x] Soft delete (trash) with restore
- [ ] Retention period for the trash
- [x] Audit log of who changed what (roles, accounts, grants, field rules, tokens, failed and rate-limited sign-ins; read at GET /api/v1/audit)
- [x] Signed preview URLs so a separate frontend can show drafts
- [x] Open a draft in the consumer site from the editor (ADR 0058)
- [x] Compare revisions
- [x] Show where a record or file is used
- [ ] Recent changes on the dashboard
- [ ] Navigation menus managed as content
