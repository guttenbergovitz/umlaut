---
title: "Contributing"
description: "The checks, branches and commit rules for changes to umlaut."
weight: 20
---

## Before you change anything

- A change to behaviour starts with the contract: the content model, `contracts/openapi.yaml` or a decision record ([ADR 0002](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0002-contract-first.md)).
- Write the test first, watch it fail, then write the code ([ADR 0003](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0003-test-first.md)). Tests are named after the behaviour they check.

## Tools

```sh
task tools:install   # golangci-lint at the version the Taskfile pins
task build           # bin/umlaut
task check           # formatting, vet, golangci-lint, tests with -race, govulncheck
```

`task check` must pass before a change is merged.

## Branches and releases

- `main` is production and carries the tags.
- `develop` is for integration. Feature branches start from `develop`.
- Branch names: `feature/<name>` for features, `docs/<name>` for documentation, `fix/<name>` for fixes.
- Merge into `develop` and `main` with a merge commit (`--no-ff`).
- Versions follow semantic versioning. The changelog is `CHANGELOG.md`, with one section per release.

## Commits

Conventional commits, in English: `feat(admin): …`, `fix(api): …`, `docs(adr): …`, `test(media): …`. Describe the change, and the reason when it is not obvious.

## Where things are recorded

- Decisions: `documentation/adr/`, listed in [decisions](../decisions/).
- Remaining work against the product scope: `documentation/product/parity.md`.
- Architecture notes and guides: `documentation/`.
