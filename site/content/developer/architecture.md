---
title: "Architecture"
description: "Layers, packages, request paths, storage and import rules — how umlaut is built today."
weight: 10
---

<!-- Copied from documentation/architecture/overview.md by task docs:generate. Edit the source instead. -->

umlaut is one Go module that builds one executable, `bin/umlaut`. The packages are arranged in layers. A
test enforces the import rules between them, so a change that breaks a layer fails the build (ADR 0017).

## Layers and import rules

| Layer | Packages in `internal/` | May import |
| --- | --- | --- |
| Shared helpers | `embed`, `richtext`, `preview`, `smtpmail`, `sesmail` | nothing; `richtext` uses `embed` |
| UI kit | `ui` | nothing |
| Domain | `schema`, `content`, `identity` | `schema` uses `richtext` and `embed`; `content` uses `schema`; `identity` nothing |
| Delivery | `webauth`, `oidc`, `forms`, `webhook`, `snapshot`, `media` | the domain, shared helpers and named packages of this layer; never storage or presentation |
| Storage | `store/...` | the domain, and `forms`, `oidc` and `webhook`, whose store interfaces it implements |
| Presentation | `admin`, `httpapi` | the domain, delivery and shared helpers; `admin` also `ui`; never `store` |

`internal/architecture/layers.go` has the exact list for each package. An import that is not on the list fails the
test, and so does a new package without a list. The commands in `cmd/` put the parts together and may import all.

## Packages

| Package | Responsibility |
| --- | --- |
| `cmd/umlaut` | the command: `serve`, `admin reset-password`, `--version`. It builds the application and nothing else |
| `internal/schema` | the content model: parsing the YAML contract and validating a record against it |
| `internal/content` | records: create, update, draft, publish, unpublish, discard, trash, approval, revisions, lists, options |
| `internal/richtext` | structured rich-text tree: validation, rendering and node types (text, images, tables, video and map embeds) |
| `internal/embed` | provider URL parsing for YouTube/Vimeo videos and map embeds (no provider HTML stored) |
| `internal/forms` | YAML-declared public forms, validation with the content validator, submission handler/store contract, SMTP notification (ADR 0059) |
| `internal/smtpmail` | SMTP mail sender used for form notifications and password reset |
| `internal/sesmail` | SES v2 HTTPS API mail sender for form notifications and password reset (ADR 0072) |
| `internal/store/sqlitestore` | the local durable store (SQLite), behind the repository interface (ADR 0007, 0008) |
| `internal/store/dynamostore` | DynamoDB store for records, slug claims, singletons, revisions, identity and form submissions, plus shared OIDC flow/rate-limit state and the installation write lock, tested against LocalStack (ADR 0051, 0052, 0054) |
| `internal/identity` | users, roles, grants, field rules, sessions, API tokens, audit; password hashing with Argon2id; TOTP second factor (ADR 0048) |
| `internal/oidc` | OpenID Connect single sign-on client with PKCE, state, nonce and verified ID tokens (ADR 0047) |
| `internal/httpapi` | the REST API under `/api/v1` and its problem responses (ADR 0021, 0023) |
| `internal/admin` | the admin panel: pages, forms, the drawer and the media views (ADR 0017, 0019) |
| `internal/ui` | the component kit, the stylesheets and the admin script (ADR 0016, 0018) |
| `internal/media` | uploads, the original store, derivatives and their presets (ADR 0027, 0029, 0049) |
| `internal/media/s3store` | S3 backend for original media files, tested against LocalStack |
| `internal/snapshot` | public snapshot writer (directory or S3 sink) for static site generation (ADR 0050, 0051) |
| `internal/webhook` | signed change notifications, their queue and delivery history (ADR 0074) |
| `internal/preview` | signed tokens for reading a draft from a site (ADR 0058) |
| `internal/webauth` | sign-in pieces shared by the API and the panel: client address, cookie and CSRF names, failure limit |
| `internal/architecture` | the layer rules, used by tests only |

## The server

`umlaut serve` builds the application from its flags and environment, then mounts three handlers on one
mux:

- `/api/v1/` — the REST API (`internal/httpapi`);
- `/api/v1/forms/` — public form definitions and anonymous form submissions when `--forms` is set (`internal/forms`);
- `/admin/` — the admin panel (`internal/admin`), with the media routes when media is configured;
- `/media/` — media library originals and derivatives served by the server (`internal/media`);
- `/healthz` — liveness response with the binary version (no store round-trip).

`UMLAUT_CATALOGUE=1` adds the development component catalogue at `/dev/catalogue`.

## Request paths

- **Public read:** `/api/v1/{type}/{id}` or `/media/...` → service → store. Published records only.
- **API write:** bearer token → `identity` permission check → `content` validation against the schema →
  store, in one transaction with revision bookkeeping (ADR 0011).
- **Admin edit:** session cookie and CSRF token → `identity` → `content` → store, then a rendered page
  from `internal/ui` components.
- **Media upload:** the admin form → `media.Upload` → original stored → publication record created. If the
  store fails, the record is rolled back.
- **Derivative:** `/media/{id}/{preset}.{ext}` → the deriver checks a disk cache, otherwise makes the
  variant with gorklet, one build per key at a time, with bounded concurrency (ADR 0026, 0027).

## Storage

Records go through a repository interface. Without flags they are kept in memory; `--db` selects SQLite
(ADR 0007) and `--dynamodb-prefix` selects DynamoDB (`internal/store/dynamostore`). A record holds its draft
and its published `live` copy, translations included (ADR 0050, 0056); revisions keep history (ADR 0011).

On DynamoDB content writes take one leased installation-wide write lock item (ADR 0054), and slug claim
changes commit in the same `TransactWriteItems` as the record update (`SetSlugClaims` is one transaction too).
Slugs are shared across locales and trashed records release their claims. The breaking-change schema gate (`gateModel`) runs on both SQLite (`--db`) and DynamoDB (`--dynamodb-prefix`)
(ADR 0010, ADR 0071); on DynamoDB the baseline YAML is an item in `<prefix>_identity` (`pk="schema"`,
`sk="applied_model"`) and is saved only after server assembly succeeds. Table/GSI provisioning and
reconciliation run explicitly via non-HTTP CLI `umlaut schema apply` and `umlaut schema reconcile` (never on
Lambda cold start); `schema apply` adds missing GSIs with `UpdateTable` and waits for `ACTIVE` per GSI.

Media originals are files under `UMLAUT_MEDIA_PATH` (`originals/`) or in S3 (`UMLAUT_MEDIA_S3_BUCKET`).
Derivative images are generated by the server on request and cached under `UMLAUT_MEDIA_PATH/cache` (or
`/tmp/media/cache` on Lambda). The public snapshot writer (`internal/snapshot`, enabled with
`--snapshot-dir` or `--snapshot-s3`) writes JSON, Markdown, index, `manifest.json` and `llms.txt` objects
only (manifest carries `snapshot_version: 1`, record JSON carries `data` plus an optional `html` rich-text map
per ADR 0075). Publish, unpublish, trash and delete write only the affected record's objects and delete
unpublished keys **after releasing the service write lock**, serialised per process and guarded by
monotonic object versions and ETag conditional writes (`VersionedSink`, ADR 0070). Durable
`public_sync_jobs` markers are written in the same repository transaction and cleared once S3 confirms
the write; failed deliveries report `public_copy_pending: true` and retry on subsequent publishes,
`SyncPublic` (full reconcile) or `ReconcilePublic` (delta drain). With the media provider attached (`serve` always attaches it),
snapshot objects also carry `assets` maps and public `html` image URLs for referenced media and write
public preset WebP variants and originals into versioned `media/<id>/<version>/` keys in the public
sink (ADR 0069); private original storage stays private and is never swept.

## Security boundaries

- Sign-in and sessions are in `webauth` and `identity`. Every form carries a CSRF token (ADR 0013).
- Roles grant actions per type with a scope (none, own, all), and field rules hide or lock fields (ADR 0012).
- Passwords and tokens are never written to the audit log or to content exports.
- Hidden fields do not leave the application boundary on public reads (ADR 0040).
- On the AWS admin stack (`deploy/lambda.yaml`, ADR 0072) the editor sits behind CloudFront (`CachingDisabled`
  for panel/API) with a WAF WebACL (common rules + rate limit on POST login/auth/forms) and an origin custom
  header `X-Umlaut-Origin-Secret` verified in constant time by middleware before `requestContext` is trusted
  (direct Function URL calls get 403). Stack parameters for secrets become `SecretsManager::Secret` resources
  referenced via dynamic references in Lambda environment.
- Public marketing pages are 100% static on the public snapshot CloudFront. Public forms POST to the WAF-protected
  admin edge only when `EnablePublicForms` opt-in and `FormsOrigins` are both configured on Lambda (amends
  ADR 0051 and ADR 0053's form boundary for form POSTs only; ADR 0059 code sharing stands).
- Mail uses SES v2 HTTPS API with IAM on Lambda when `UMLAUT_SES_REGION` is set, or SMTP locally. Password reset
  and form notification mails complete synchronously before the HTTP response (reset has a 500 ms minimum
  response-time floor; replaces the old post-response reset goroutine that Lambda could freeze mid-send).

## Testing layers

- Unit and package tests next to the code; behaviour-named tests (ADR 0003).
- Contract tests: the REST routes are checked against `contracts/openapi.yaml`, and responses against it
  (ADR 0021).
- Architecture test: the layer rules above.
- Browser tests in `e2e/`, run by Playwright against the real server.
- `task check` runs formatting, vet, the linter with the pinned version, tests with the race detector and
  the vulnerability check.

## Decisions

The reasons for each part are in `documentation/adr/`. Start with ADR 0002 (contract first), 0003 (test
first) and 0017 (admin architecture).
