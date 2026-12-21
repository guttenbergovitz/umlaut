# ADR 0010: Schema change gate

- **Status:** Accepted
- **Date:** 2026-12-21

## Context

The content model is code-like YAML (ADR 0004). Changing it while records exist can make
stored data invalid: a required field with no value, a select option that no longer exists,
a field that vanished. The service would then refuse to update those records, or silently
serve data that no longer matches the model.

## Decision

On start, the server compares the model it is given with the model last applied to the
durable store.

Breaking changes stop the start, and each one is listed. The operator accepts them with
`--accept-schema-change`. Non-breaking changes are applied without a flag.

Breaking changes:

- a collection is removed;
- a field is removed;
- a field changes type;
- a field becomes required;
- a new field is required (existing records have no value for it);
- `max_length` becomes smaller, or a limit is added where there was none;
- an option is removed from a `select` field.

Non-breaking changes:

- a collection is added;
- an optional field is added;
- a field stops being required;
- `max_length` grows or a limit is removed;
- an option is added to a `select` field.

The memory store keeps no model between runs, so the gate does not apply to it.

## Consequences

- The comparison is a pure function over two models, so it is unit-tested without a database.
- The applied model is stored in the SQLite file, in a table of its own.
- A semantic diff, not a hash: a reordered YAML file does not count as a change.
- Dry-run planning and data migrations are out of scope. A breaking change is handled by
  the operator: fix the data, then accept.
