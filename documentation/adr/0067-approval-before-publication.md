# 0067 Approval before publication

- Status: Accepted
- Date: 2026-12-27

## Context

Anyone who may publish a type can publish any draft. A team with a second pair of eyes, a legal check or a client
sign-off cannot require it (`umlaut-tdt.19`). The reference answers this in its ADR 0085; scheduling
(`umlaut-tdt.18`) depends on the answer, because a scheduled text must be the approved one.

## Options considered

1. Do nothing; give publish rights to reviewers only. No record of what was checked, and no way to ask for it.
2. A flag "approved" on the record, cleared by every write. Every write path has to remember to clear it.
3. An approval that names the content it covers, by a digest of the draft and its translations. A change makes the
   approval stop matching by itself.
4. Named workflow states and chains of reviewers.

## Decision

Option 3, for types that ask for it. `workflow: approval` on a collection; without it nothing changes.

**Steps.** An editor with `update` asks for review. A user with the new `approve` action approves, or rejects with a
note. Publishing needs an approval that matches the current draft; a user with `publish` then publishes. Approval does
not publish by itself.

**Binding.** A request and a decision store the digest of the draft and translations they were made about. Saving,
discarding or restoring changes the draft, so the digest no longer matches and the record is a draft again. Saving the
approved text back makes it match again, which is the same text the reviewer saw.

**Own work.** Neither anyone who asked for review of the draft nor the one who last changed it may approve it. This is
refused in the service, not only hidden in the panel. It holds for administrators too.

**Rights.** `approve` is granted to the built-in `admin` role; other roles get it per type. Asking needs only
`update`.

**API.** Publishing an unapproved draft of such a type is refused with 409, for tokens as well. The first slice has
no API to ask or decide.

**Panel.** The publishing card shows the state (draft, waiting for review, approved, rejected with its note) and the
buttons the viewer may use. The dashboard lists what waits for review.

## Consequences

- A record published before the type asked for approval stays public; its next change needs approval.
- A project with a single account cannot publish a type that asks for approval.
- Unpublish and move to trash are not gated.
- The request, the decision, its author and time are stored on the record by every store. Each decision is also a
  line in the server log; there is no separate audit trail.
- Not included: chains of reviewers, assigning a reviewer, e-mail notices, comments.
