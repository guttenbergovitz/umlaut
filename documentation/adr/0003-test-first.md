# ADR 0003: Test-first development with behaviour-named tests

- **Status:** Accepted
- **Date:** 2026-12-20

## Context

Correctness depends on rules such as who may read a record, what publication
means, and how validation rejects bad input. Those rules are easy to break and hard
to see in review.

## Options considered

### Option A: Tests after implementation

- Benefits: less upfront work.
- Costs and risks: tests confirm what the code does, not what it should do.

### Option B: Red, green, refactor, with behaviour-named tests

- Benefits: each rule is written down as a failing test before the code exists. A
  test name states the behaviour, so a failing test explains the rule.
- Costs and risks: slower first drafts. Tests need upkeep when behaviour changes on
  purpose.

### Option C: A BDD framework such as godog

- Benefits: specifications in plain language, shared with non-developers.
- Costs and risks: a new dependency and a second test runner. Not justified for the
  proof of concept.

## Decision

Use option B:

1. Write a test for the behaviour. Run it and see it fail for the expected reason.
2. Write the smallest code that makes it pass.
3. Refactor with the tests green.

Test names follow the form `Test<Subject>_<Behaviour>`, for example
`TestPublish_RejectsDraftWithoutRequiredTitle`. A test that needs several steps may use
subtests, each named for the behaviour it checks.

Option C is revisited if non-developers need to read and review specifications. The
`given/when/then` form is not required; the test name carries the behaviour.

## Consequences

- No change ships without a test for its behaviour, and the `task check` gate runs
  every test with the race detector.
- Bug fixes start with a test that reproduces the bug.
