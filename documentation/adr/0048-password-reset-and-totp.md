# 0048 Password reset and TOTP sign-in

- Status: Accepted
- Date: 2026-12-22

## Context

Accounts lose passwords, and a password alone is a weak guard for an administrator. The panel needs a
self-service reset that does not reveal which accounts exist, and an optional second factor.

## Options considered

1. Reset only by an administrator from the command line. Works for one operator, not for a team.
2. A reset link with an account-specific answer. Reveals which accounts exist.
3. A reset link with a generic answer, a single-use token stored as a digest, and an optional TOTP second
   factor.

## Decision

Option 3.

**Reset.** A user asks for a reset by login or e-mail. The answer is always the same. Only active accounts
with an e-mail address receive a link, built from `UMLAUT_PUBLIC_BASE_URL`, never from the request's host.
The token is 32 random bytes, sent once and stored as a SHA-256 digest. It expires after 30 minutes and
works once; a new request revokes earlier tokens for the account. Completing the reset applies the password
policy and ends every session for the account. Requests are rate limited like sign-in (ADR 0013).
The feature is off unless SMTP and `UMLAUT_PUBLIC_BASE_URL` are both set. Without them, the command-line
reset (ADR 0006 and the administrator tools) is the only recovery path.

**TOTP.** Enrolment is on the account page: a secret is shown as a code and as text, and one correct code
confirms it. Secrets are encrypted with a key from the environment. Recovery codes are shown once and kept
as digests. Sign-in asks for a code after the password, and failed codes count against the same limiter.

## Consequences

- Reset and second factor are opt-in; a deployment without e-mail keeps the command-line path.
- Encryption keys become an operator secret to back up and rotate.
- Token and recovery-code tables are added to the storage schema.
