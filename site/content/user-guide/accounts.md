---
title: "Accounts and roles"
description: "Users, roles, permissions per content type, field rules, API tokens and the audit log."
weight: 50
aliases:
  - "/guide/accounts/"
---

Several people edit, but not all of them should publish, or see every field. This page sets who may do what, per content type and per field. A token lets a program act within the role it was given.

**Use this when** more than one person or program writes to umlaut.
**Not here** you need single sign-on. Sign-in is by password and authenticator app for now; OIDC is planned.

## Users and sessions

Users sign in to the panel with a login and password. Sessions carry a CSRF token; every form checks it. Repeated failed sign-ins are rate limited per client address. Behind a proxy, list its addresses in `UMLAUT_TRUSTED_PROXIES` so the forwarded client address counts.

The first administrator comes from `UMLAUT_ADMIN_USERNAME` and `UMLAUT_ADMIN_PASSWORD`, and is created once.

## Roles and permissions

A role grants actions on each content type: read, create, update, delete, publish. A grant has a scope:

- **none**: no access;
- **own**: only records the user created;
- **all**: every record.

Field rules make a field **hidden** or **read-only** for a role. A hidden field is left out of every response that carries a record, and a save keeps its stored value; a read-only field is shown but a save keeps its stored value too (see [ADR 0012](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0012-users-roles-permissions.md)).

The **Roles** page holds the permission matrix for each role and type.

## API tokens

The **Account** page lets a user change their password and create API tokens. A token is shown once, when it is created. Revoke it from the same page.

## Audit log

Users with `users.manage` see the audit log: who changed what, and when. Each event says who did what to what. It never holds a password or a token.

## Resetting a password from the command line

```sh
read -s NEW_PASSWORD && printf '%s\n' "$NEW_PASSWORD" | bin/umlaut admin reset-password --db umlaut.db --login root --password-stdin
```

The reset ends that account's sessions and tokens.
