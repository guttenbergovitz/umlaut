---
title: "Architecture"
description: "The packages of umlaut and the rules between them."
weight: 10
---

umlaut is one Go module. The layers are kept apart by import rules that a test checks (`internal/architecture`, [ADR 0017](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0017-admin-panel-architecture.md)).

| Package | Holds |
| --- | --- |
| `cmd/umlaut` | the command: `serve`, `admin reset-password`, `--version`; it wires the packages together |
| `internal/schema` | the content model: parsing the YAML and the field types |
| `internal/content` | records: validation, drafts and publishing, revisions, lists and options |
| `internal/store/sqlitestore` | the durable store, behind the repository interface |
| `internal/identity` | users, roles, grants, field rules, sessions, tokens, audit; password hashing with Argon2id |
| `internal/httpapi` | the REST API under `/api/v1`, and the problem responses |
| `internal/admin` | the admin panel: pages, forms, the drawer and the media views |
| `internal/ui` | the component kit and its stylesheets and scripts (see [the UI kit](../ui-kit/)) |
| `internal/media` | uploads, presets, the derivative cache and the public media routes |
| `internal/webauth` | sign-in pieces shared by the API and the panel: client address, session and CSRF names, failure limit |

The content model and the API contract are the sources of truth. Code follows them, and tests read them (see [ADR 0002](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0002-contract-first.md)).
