# 0015 Relations, references and taxonomies

- Status: Accepted
- Date: 2026-12-21

## Context

Content refers to other records: an article has an author, many tags, a parent topic. Deleting a
referenced record must not leave dangling IDs.

## Options considered

### Option A: relation fields with declared targets, checked on write, delete refused while referenced

- Benefits: the model says what each reference points at; the check is simple and exact.
- Costs and risks: delete scans referencing collections; writes are serialised in the service.

### Option B: nullable references, dangling IDs tolerated

- Benefits: no scans, no locking.
- Costs and risks: broken references appear in delivery; the editor cannot tell what is missing.

## Decision

Option A. A `relation` names one collection in `to:`. With `multiple: true` it holds a list of
distinct IDs. Writes check that each target exists. `DELETE` is refused with 409 naming the first
blocking record in name order; a self-reference does not block its own delete. A taxonomy is a
collection marked `taxonomy: true`; `hierarchical: true` adds one parent relation to itself, and an
update that would make a term its own ancestor is refused. Record labels come from `label:`, a field
or a `{field}` pattern, falling back to title, name, then ID.

## Consequences

- Writes are serialised by the service lock. That holds for one process only; several processes
  need storage-level locking or unique indexes (open in parity).
- Relations inside groups and blocks are not supported yet; they need per-entry reference checks.
