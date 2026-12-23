---
title: "Access and administration"
description: "15 of 22 done."
weight: 60
stage: "1"
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Persisted user accounts with a disabled state (store, service and HTTP endpoints; no admin UI yet)
- [x] Built-in roles: admin, editor, viewer (defaults as in the reference)
- [ ] Custom roles, created without code changes (service and grants done; HTTP endpoints for roles and rules done)
- [x] Permissions per role, per content type: create, read, update, delete, publish (none and all)
- [x] Own scope: records keep their creator; lists, reads and changes are limited to them
- [ ] Record-level scope per action: none, own records, all records
- [x] Field-level permissions: editable, read-only, hidden
- [ ] Collection-level permissions
- [x] Admin sessions in cookies with CSRF protection (HTTP; no admin UI yet)
- [x] Personal API tokens, revocable, stored as hashes (REST checks each route)
- [x] Argon2id password hashes with parameters stored per hash
- [x] Sign-in rate limit: 10 failures per 15 minutes per address and per login, same as the reference
- [x] Forwarded client address believed only from configured proxies
- [x] Last active administrator cannot be disabled or demoted
- [ ] Password reset by e-mail
- [x] Two-factor sign-in with a one-time code
- [x] Optional single sign-on through OpenID Connect, with local break-glass login
- [x] Command-line tools: reset an admin password (`umlaut admin reset-password --password-stdin`)
- [x] Create the first admin (through the serve environment, UMLAUT_ADMIN_USERNAME and UMLAUT_ADMIN_PASSWORD)
- [ ] Command-line tools: start a new project
- [ ] Admin interface: forms generated from the model, navigation per collection, list views
- [ ] Access policy for automated agents
