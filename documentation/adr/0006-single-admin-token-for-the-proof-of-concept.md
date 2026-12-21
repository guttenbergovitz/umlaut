# ADR 0006: A single admin token for the proof of concept

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

Writes and drafts must be protected before the API is reachable from anywhere. The
proof of concept has no user accounts, so there is no identity to check.

## Options considered

### Option A: User accounts with sessions and roles

- Benefits: the full model of the product, with per-user audit.
- Costs and risks: passwords, hashing, sessions, CSRF, and a storage layer. Far beyond
  the proof of concept.

### Option B: One bearer token from the environment

- Benefits: small, testable, and enough to keep writes and drafts away from anonymous
  callers. Compared in constant time.
- Costs and risks: no per-person audit. The token is a shared secret that must be
  rotated by restarting the process.

### Option C: Writes open, reads public

- Benefits: nothing to configure.
- Costs and risks: anyone can publish content. Rejected.

## Decision

Use option B. The token comes from `UMLAUT_ADMIN_TOKEN`. With no token set, no request
is an admin: writes are refused and drafts are hidden. The comparison uses
`crypto/subtle`.

## Consequences

- Accounts, roles and audit are a separate ADR, to be written before any production
  use.
- The token is read once at start-up. Rotating it means restarting the process.
