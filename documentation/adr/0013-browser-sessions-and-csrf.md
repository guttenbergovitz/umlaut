# 0013 Browser sessions and CSRF protection

- Status: Proposed
- Date: 2026-12-21

## Context

The admin panel runs in a browser. Bearer tokens (ADR 0012) suit scripts and agents, but a
browser cannot keep them safe from page scripts, and a bearer token sent by a browser must be
stored in script-readable memory. Browsers also send cookies on cross-site requests unless
told not to, which makes cookie-authenticated writes forgeable without a check.

## Decision

- `POST /api/v1/admin/session` checks a login and password, creates a session that lasts 12
  hours, and sets the cookie `umlaut_session` with `HttpOnly`, `SameSite=Strict`, `Path=/`,
  and `Secure` when the request is TLS. It shares the sign-in failure limit with
  `POST /api/v1/auth/token`.
- The session token is random; only its SHA-256 digest is stored. Expired and disabled
  sessions are refused.
- Each session has a CSRF token. It is returned once at sign-in and again by
  `GET /api/v1/admin/session` for the panel to keep. Every write (POST, PUT, DELETE) made with
  the cookie must send it in `X-CSRF-Token`; otherwise 403. Reads need none.
- Bearer-token calls need no CSRF token: a browser does not attach them by itself.
- `DELETE /api/v1/admin/session` ends the session and clears the cookie.

## Consequences

- A cookie is not usable from another site, and a forged write needs the CSRF token as well.
- Behind a TLS-terminating proxy, `Secure` is off unless the proxy is trusted for TLS; this
  needs a follow-up before the panel ships.
- The CSRF token is stored in plain text in the session row, so the panel can read it again.
  A database read therefore gives an attacker the CSRF token, but the session digest still
  hides the cookie value. Revisit this if the panel can keep the token itself.
- The static administrator token is still accepted as a bearer token (bridge, ADR 0012).
