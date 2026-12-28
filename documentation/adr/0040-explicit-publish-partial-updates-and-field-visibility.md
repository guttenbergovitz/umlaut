# 0040 Explicit publish, partial updates and field visibility

- Status: Superseded in part by 0076
- Date: 2026-12-22

## Context

Clients publish, update and read records. Three habits cause trouble: a publish that runs on a draft
the client has not seen, updates that clear fields the client did not send, and public reads that leak
fields a role keeps private.

## Options considered

1. Publish implied by save. A save publishes whatever the draft holds, even when someone else changed it.
2. Full replacement on update. Clients must send every field, and any omission clears a value.
3. Pinned publish, partial updates, and field visibility applied before any public read.

## Decision

Option 3.

**Publishing.** A publish may be pinned to a revision with `If-Match`. If the draft has moved on, the
publish is refused with `412 Precondition Failed` (ADR 0049). Records expose their draft revision so clients have a value to pin to. A
save that succeeds and whose publish then fails keeps the save, and the response names the saved revision.

**Updates.** Updates are partial, sent as a JSON Merge Patch (ADR 0049). Fields the client omits keep their stored values, and `null` clears a
field. Fields the caller may not write keep their values, as before. Full replacement is not offered.

**Visibility.** A field a role keeps private is removed at the application boundary, before any public read
is resolved. This covers lists, lookups, singletons, filters, sorting and references. Each public surface
has a test for hidden fields.

## Consequences

- Clients that relied on omitted fields being cleared must send `null`. This is a breaking change for those
  clients and needs a version note (ADR 0022).
- A publish races are visible to the client instead of silently overwriting another editor's draft.
- Hidden fields cannot leak through a new public route, because the boundary is shared.
