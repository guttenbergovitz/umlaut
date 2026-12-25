# 0055 Editorial surface before AWS wiring

- Status: Accepted
- Date: 2026-12-25

## Context

The AWS runtime has code and templates but no account to verify them (ADR 0051, ADR 0054). Editors
lack things they meet every day: translations cannot be written, rich text has no image control, a
record cannot take a new upload, and a draft cannot be opened in the site that will show it. ADR 0053
already puts localisation and inline upload in scope.

## Options considered

1. **Finish AWS first.** Deploys a panel that editors cannot fully use, and needs an account first.
2. **Editorial surface first, then wiring.** Work can start now and is testable locally.
3. **Both at once.** One maintainer; splits attention.

## Decision

Option 2. Work follows the waves in `documentation/product/editorial-surface.md`: what hurts daily,
then what speeds up editing, then editorial process. AWS deployment and measurement follow wave 1.
The scope of ADR 0053 does not change.

## Consequences

- AWS tasks drop to priority 2. Their code on `main` stays.
- Tables and embeds in rich text (ADR 0031) stay unbuilt, as ADR 0053 requires a concrete need.
- New editorial features must keep working on DynamoDB, so wiring does not fall behind.
