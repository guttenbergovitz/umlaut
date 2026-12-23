---
title: "Editorial workflow"
description: "9 of 13 done."
weight: 50
stage: "2"
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Draft and published states; publish and unpublish
- [x] Changes made after publication stay as draft until published
- [x] Revision history on every write
- [x] Restore an earlier revision (recorded as a new revision)
- [x] Discard changes made after the last publication
- [x] First and last publication times on each record, as RFC 3339 timestamps
- [x] Retention limit for revisions that keeps the latest publication
- [x] Optimistic concurrency: refuse a save over a newer version
- [ ] Approval step before publication
- [ ] Soft delete (trash) with a retention period
- [x] Audit log of who changed what (roles, accounts, grants, field rules, tokens, failed and rate-limited sign-ins; read at GET /api/v1/audit)
- [ ] Signed preview URLs so a separate frontend can show drafts
- [ ] Navigation menus managed as content
