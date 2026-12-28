---
title: "Accounts and roles"
description: "Users, roles, permissions per content type, field rules, API tokens and the audit log."
weight: 50
aliases:
  - "/guide/accounts/"
---

Several people edit, but not all of them should publish, or see every field. This page sets who may do what, per content type and per field. A token lets a program act within the role it was given.

**Use this when** more than one person or program writes to umlaut.
**Not here** you need a directory of users or a second login system for each program. Single sign-on is below.

## Users and sessions

Users sign in to the panel with a login and password. Sessions use an HttpOnly, SameSite=Strict cookie (marked `Secure` on TLS, or on HTTPS requests forwarded by proxies listed in `UMLAUT_TRUSTED_PROXIES`) and carry a CSRF token; every form checks it. Repeated failed sign-ins are rate limited per client address. Behind a proxy, list its addresses in `UMLAUT_TRUSTED_PROXIES` so both the forwarded client address and forwarded `https` protocol are trusted.

The first administrator comes from `UMLAUT_ADMIN_USERNAME` and `UMLAUT_ADMIN_PASSWORD`, and is created once.

## Forgotten password

Set all three to show **Forgot your password?** on the sign-in page:

```bash
UMLAUT_SMTP_URL=smtp://user:password@smtp.example.org:587
UMLAUT_SMTP_FROM=cms@example.org
UMLAUT_PUBLIC_BASE_URL=https://cms.example.org   # the panel's address; links are built from it
```

- Ask by login or e-mail address. The answer is the same whether or not an account matches.
- A link goes only to an active account that has an e-mail address and a password. An account that
  signs in only through single sign-on gets none. Several accounts with one address each get their own.
- An administrator sets an address on the account's page: **Users**, then the login.
- The link works once, for 30 minutes. A new request, a new password or a new address ends it.
- A reset ends the account's sessions and API tokens. A second factor stays on.
- Requests are limited like sign-ins.

Without these settings, use the command line below.

## Single sign-on

Set `UMLAUT_OIDC_ISSUER_URL`, `UMLAUT_OIDC_CLIENT_ID`, `UMLAUT_OIDC_CLIENT_SECRET` and `UMLAUT_OIDC_REDIRECT_URL` together. Setting only some of them stops the server. The sign-in page then shows a single sign-on button. The password form stays, so you can always get in when the provider is down.

An editor signs in through the provider in one of two ways:

- the external identity is already linked to their account, or
- the provider says the e-mail address is verified, and an account has that address. The link is then stored, so the next sign-in needs no e-mail.

Set the address on an account with `umlaut admin set-email --db <file> --login <login> --email <address>`. A subject alone never matches an account.

With `UMLAUT_OIDC_AUTO_PROVISION=true`, an unknown verified address gets a new account in `UMLAUT_OIDC_DEFAULT_ROLE`. That role cannot be `admin`; administrators are still created by hand.

Anything else is refused and written to the audit log. The refusal page does not say which addresses have accounts. Second factors are the provider's job on these sign-ins.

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
