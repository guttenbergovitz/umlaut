# 0054 Shared state across instances

- Status: Accepted
- Date: 2026-12-25

## Context

ADR 0051 runs the admin plane on Lambda, where several instances can serve at once and any of them can
be discarded. Pending OIDC flows, failed sign-in counts and the content write lock lived in memory, so
each instance had its own. An attacker got one limit per instance, and two writes could pass the same
reference, slug or revision check.

## Options considered

1. **Lambda reserved concurrency of 1.** No code, but the panel loads several requests at once and they
   would be throttled. Counts and flows would still be lost on a cold start.
2. **Conditional writes for every check-then-write.** No lock, but each rule needs its own condition and
   transaction, and the public copy would still need ordering.
3. **Keep the state in DynamoDB, with one leased lock for content writes.** Small, and keeps the rules
   the service already has.

## Decision

Option 3, on the DynamoDB backend only. Flows and failed sign-ins are items in the identity table. A
failure is appended with one update, so concurrent failures are all counted. Content writes also take
one leased item in that table; a writer that waits longer than 10 seconds gets 409. Sign-in and bearer
requests are refused when the limit store cannot be reached.

## Consequences

- One write at a time for the whole installation. Editorial traffic is human-paced, so this is accepted.
- The lease lasts one minute and is not renewed. The Lambda timeout must be shorter.
- The limit is checked before the password and counted after it, so requests already in flight can
  pass the limit together, as in one process.
- Expired items are removed only when TTL is enabled on the `ttl` attribute of the identity table. The
  deployment template must enable it.
- SQLite and memory installations are unchanged.
