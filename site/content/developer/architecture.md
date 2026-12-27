---
title: "Architecture"
description: "How umlaut separates its layers, packages, and runtime planes — enforced by automated tests."
weight: 10
---

umlaut is a single Go module structured in clean layers. Architectural boundaries are not left to convention:
an automated test (`internal/architecture/layers_test.go`) fails the build if a package imports a layer it
should not know about
([ADR 0017](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0017-admin-panel-architecture.md)).

## Packages

| Package | Responsibility |
| --- | --- |
| `cmd/umlaut` | CLI entry point (`serve`, `admin reset-password`, `admin set-email`, `--version`); wires services together and owns configuration |
| `internal/schema` | YAML content model parsing, strict validation, field types, access patterns, and breaking-change diffing |
| `internal/content` | Record lifecycle: validation, draft/live separation, publishing, revisions, relations, taxonomies, singletons, slug claims, and snapshot publishing |
| `internal/store/sqlitestore` | Default durable store behind the repository contract, using SQLite with expression indexes for declared access patterns (ADR 0007, 0052) |
| `internal/store/dynamostore` | DynamoDB backend for records, singletons, revisions, identity and form submissions, verified against LocalStack via the shared contract tests (ADR 0051, 0052) |
| `internal/identity` | Users, roles, permissions, field rules, sessions, personal API tokens, audit log, Argon2id password hashing, and TOTP two-factor authentication (ADR 0012, 0048) |
| `internal/oidc` | OpenID Connect client supporting authorisation code flow with PKCE (S256), single-use state and nonce, and verified ID tokens (ADR 0047) |
| `internal/httpapi` | Versioned REST API under `/api/v1`, RFC 9457 problem details, `ETag` / `If-Match` concurrency checks, and bearer-token rate limiting (ADR 0021, 0023, 0040) |
| `internal/admin` | Server-rendered admin panel: pages, forms, inline drawers, media workspace, account security, and SSO routes (ADR 0017, 0019) |
| `internal/ui` | Self-contained `templ` component kit, stylesheets, scripts, and generated icons with zero domain imports (see [the UI kit](../ui-kit/)) |
| `internal/forms` | Public form definitions, their endpoints and the submission store contract (ADR 0044, 0059) |
| `internal/smtpmail` | Plain text mail over SMTP, TLS only across a network |
| `internal/media` | Media uploads, original file handling, preset configuration, single-flight derivative generation via `gorklet`, and public media routes (ADR 0026–0029) |
| `internal/media/s3store` | S3-backed store for original media files, verified against LocalStack |
| `internal/snapshot` | Static snapshot publisher (`content.Publisher`) writing JSON objects, per-type indexes, and `manifest.json` to a directory or S3 bucket (ADR 0050, 0051) |
| `internal/webauth` | Shared sign-in utilities for the API and panel: trusted proxy IP handling, cookie/CSRF names, and failure rate limits |
| `internal/architecture` | Test-only guard enforcing the import rules between layers |

## Design principles that keep it simple

- **Contract-first.** Changes to the YAML content model or the `/api/v1` surface start in `contracts/`
  before implementation ([ADR 0002](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0002-contract-first.md)).
- **Shared repository contract suites.** Every storage backend (`memory`, `sqlitestore`, and `dynamostore`
  on LocalStack) is verified against the same `contracttest` suites for both content and identity.
- **No hidden scans, no embedded cache layer.** Reads go strictly through declared access patterns
  ([ADR 0052](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0052-declared-access-patterns.md)),
  and umlaut deliberately avoids embedding `bbolt` in front of DynamoDB
  ([ADR 0053](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0053-scope-trim-and-no-embedded-bbolt-cache.md)).
- **Static public plane.** `examples/static-site` demonstrates building complete HTML pages solely from the
  published snapshot objects — no running CMS required.
