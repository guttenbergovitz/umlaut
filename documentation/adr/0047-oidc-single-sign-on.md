# 0047 OpenID Connect single sign-on

- Status: Accepted
- Date: 2026-12-22

## Context

Organisations keep staff accounts in an identity provider. Editors should sign in with it, and the
panel should not hold a second password for them. Sign-in must stay optional; the local administrator
path has to keep working.

## Options considered

1. Keep local accounts only. Duplicates the provider's accounts and their lifecycle.
2. Trust a forwarded header from a proxy. Anyone who can reach the server could forge it.
3. OpenID Connect with the authorisation code flow, verified ID tokens, and account linking by a verified
   e-mail address.

## Decision

Option 3, optional.

- Configuration is `UMLAUT_OIDC_ISSUER_URL`, `UMLAUT_OIDC_CLIENT_ID`, `UMLAUT_OIDC_CLIENT_SECRET` and
  `UMLAUT_OIDC_REDIRECT_URL`. They are required together; a partial set stops the start. Issuer and
  redirect addresses use `https`, except `localhost`, `127.0.0.1` and `[::1]`.
- `UMLAUT_OIDC_AUTO_PROVISION` is `false` by default. When it is on, `UMLAUT_OIDC_DEFAULT_ROLE` names the
  role of new accounts, and that role cannot be the administrator role.
- Flow: authorisation code with PKCE (S256), a random `state` and `nonce` held server-side with a short
  expiry, and ID token verification by a maintained library. The sign-in page shows the SSO button only
  when OIDC is configured.
- Linking: an identity links to an account by a verified e-mail address (`email_verified` true), and the
  provider `sub` is stored with the link. A `sub` alone never matches an account. Once linked, the account
  signs in by its identity.

## Consequences

- Sign-in with the local administrator stays available when the provider is down.
- Accounts need an e-mail address, set by an administrator when it is missing.
- A new table holds identities, migrated like the other tables (ADR 0008).
