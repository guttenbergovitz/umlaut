# ADR 0004: Content types defined in YAML

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

Editors and developers need one readable definition of the content model. The
definition should be reviewed and versioned with the code, like Seder's model.

## Options considered

### Option A: Go structs as the model

- Benefits: type checking at compile time.
- Costs and risks: editors cannot change the model without a release, and the model
  is tied to one language.

### Option B: YAML file parsed at startup

- Benefits: readable, reviewed like code, and independent of the implementation.
  The same file can be used by a future implementation in another language.
- Costs and risks: validation happens at runtime and must be tested thoroughly. A
  YAML parser is a dependency.

## Decision

Use option B. The format follows Seder's ADR 0004 closely enough that a model can be
moved between the two, and differs where the proof of concept needs fewer features.
The parser is `gopkg.in/yaml.v3`, the only dependency the proof of concept adds.

## Consequences

- Every rule in the model (required fields, length limits, field types) has a test
  that loads an invalid file and checks the error.
- The format is part of the contract in `contracts/`. Changing it needs an ADR.
