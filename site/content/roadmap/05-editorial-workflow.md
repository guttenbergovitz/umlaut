---
title: "Editorial workflow"
description: "6 of 17 done."
weight: 50
stage: "2"
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Draft and published states; publish and unpublish
- [ ] Changes made after publication stay as draft until published (not yet: an edit changes the live record at once)
- [x] Revision history on every write
- [x] Restore an earlier revision (recorded as a new revision)
- [x] Discard changes made after the last publication
- [ ] First and last publication times on each record, as RFC 3339 timestamps
- [x] Retention limit for revisions that keeps the latest publication
- [ ] Optimistic concurrency: refuse a save over a newer version
- [ ] Scheduled publication and expiry
- [ ] Approval step before publication
- [ ] Scheduled revisions
- [ ] Soft delete (trash) with a retention period
- [x] Audit log of who changed what (roles, accounts, grants, field rules, tokens, failed and rate-limited sign-ins; read at GET /api/v1/audit)
- [ ] Signed preview URLs so a separate frontend can show drafts
- [ ] Navigation menus managed as content
- [ ] Forms with submissions, including uploads
- [ ] Browse and export form submissions
