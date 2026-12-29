# ADR 0080: Permissions live only in the role matrix

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

Two lines of `parity.md` are open and wait for a decision (`umlaut-8wp`):

- "Record-level scope per action: none, own records, all records".
- "Collection-level permissions (clarify scope against per-type grants above)".

A review of the code shows that the first one is built. ADR 0012 decided a matrix of role, content type and action,
with the scope `none`, `own` or `all`. The API and the panel both enforce it, the Roles page edits it, and approval
(ADR 0067) is one more action in it. The line in `parity.md` is out of date.

The second one has no separate meaning for a user: a grant is already given per content type. What is left is one
sentence of ADR 0012 that was never built: "Content types may declare allowed roles per action in the model. An
unknown role name stops the start." `access.md` repeats it in section 4. The reference CMS has such a declaration
because its first version had only three fixed roles; its custom roles, with a matrix like ours, came later.

So the question is whether the model file should also say who may do what.

## Options considered

### Option A: only the matrix

- Benefits: one place to look when someone asks "why can this person not publish?". An administrator changes it
  without a deployment, and the audit log records who did.
- Costs and risks: permissions are not in the repository. A new environment starts with the built-in defaults, and
  an administrator sets the grants there again, by hand or through the API.

### Option B: roles in the model, as ADR 0012 says

- Benefits: the rule is reviewed and deployed with the model. It is the same in every environment.
- Costs and risks: two sources that can disagree, so each check, page and error must say which one refused. Custom
  roles are stored data, so the start of the server would depend on them: deleting a role could stop the next start,
  and a new environment could not start before its roles exist.

### Option C: a wider rule for a group of types, or for all types

- Benefits: fewer grants to set when a model has many types.
- Costs and risks: an order of precedence between the wide rule and the grant of one type. No project has asked for it.

## Decision

Option A. The matrix of ADR 0012 is the only source of permissions on content. The model does not name roles.

This replaces one sentence of ADR 0012, about content types that declare allowed roles, and the rule in section 4 of `access.md`.
The rest of ADR 0012 stays.

After acceptance:

- Section 4 of `access.md` says that the model does not declare roles, and ADR 0012 gets a note that points here.
- Both lines in `parity.md` are marked done, with a reference to ADR 0012 and this record.
- No code changes.

## Consequences

- `umlaut-8wp` closes without new code.
- Setting up a second environment means setting its grants again. If that becomes a burden, a command that exports and
  imports roles solves it without a second source.
- A model file from the reference CMS that declares roles per action must have them removed.

## Not included

- The Roles page shows `none` for a built-in role that uses its defaults, and saving the page then takes those rights
  away. This is a defect against ADR 0012, tracked as a bug and fixed on its own.
- Rights that depend on the value of a field, such as "only records of my region".
- API tokens with fewer rights than their owner.
