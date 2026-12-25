# Architecture

umlaut is one Go module that builds one executable, `bin/umlaut`. The packages are arranged in layers. A
test enforces the import rules between them, so a change that breaks a layer fails the build (ADR 0017).

## Layers and import rules

| Layer | Packages | May import | Must not import |
| --- | --- | --- | --- |
| Domain | `internal/schema`, `internal/content`, `internal/identity`, `internal/store/...` | each other, shared helpers | `internal/admin`, `internal/ui`, `internal/httpapi` |
| Presentation | `internal/admin`, `internal/httpapi` | the domain, through services | `internal/store` directly (admin) |
| UI kit | `internal/ui` | nothing from the domain or presentation | the domain, `internal/admin`, `internal/httpapi` |
| Delivery | `internal/media`, `internal/webauth` | the domain services and shared helpers | the presentation layer |

The rules live in `internal/architecture/layers.go`. Add a rule there when a new layer appears.

## Packages

| Package | Responsibility |
| --- | --- |
| `cmd/umlaut` | the command: `serve`, `admin reset-password`, `--version`. It builds the application and nothing else |
| `internal/schema` | the content model: parsing the YAML contract and validating a record against it |
| `internal/content` | records: create, update, draft, publish, unpublish, discard, revisions, lists, options |
| `internal/store/sqlitestore` | the durable store, behind the repository interface (ADR 0007, 0008) |
| `internal/store/dynamostore` | DynamoDB spike for records, singletons, revisions and identity, tested against LocalStack (ADR 0051, 0052) |
| `internal/identity` | users, roles, grants, field rules, sessions, API tokens, audit; password hashing with Argon2id; TOTP second factor (ADR 0048) |
| `internal/oidc` | OpenID Connect single sign-on client with PKCE, state, nonce and verified ID tokens (ADR 0047) |
| `internal/httpapi` | the REST API under `/api/v1` and its problem responses (ADR 0021, 0023) |
| `internal/admin` | the admin panel: pages, forms, the drawer and the media views (ADR 0017, 0019) |
| `internal/ui` | the component kit, the stylesheets and the admin script (ADR 0016, 0018) |
| `internal/media` | uploads, the original store, derivatives and their presets (ADR 0027, 0029, 0049) |
| `internal/media/s3store` | S3 backend for original media files, tested against LocalStack |
| `internal/snapshot` | public snapshot writer (directory or S3 sink) for static site generation (ADR 0050, 0051) |
| `internal/webauth` | sign-in pieces shared by the API and the panel: client address, cookie and CSRF names, failure limit |
| `internal/architecture` | the layer rules, used by tests only |

## The server

`umlaut serve` builds the application from its flags and environment, then mounts three handlers on one
mux:

- `/api/v1/` — the REST API (`internal/httpapi`);
- `/admin/` — the admin panel (`internal/admin`), with the media routes when media is configured;
- `/media/` — public media files and derivatives (`internal/media`).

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

Records go through a repository interface. SQLite is the durable store (ADR 0007). Originals and derivative
cache are files under `UMLAUT_MEDIA_PATH`. A record holds its draft and its published snapshot, translations included (ADR 0056); revisions
keep history (ADR 0011).

## Security boundaries

- Sign-in and sessions are in `webauth` and `identity`. Every form carries a CSRF token (ADR 0013).
- Roles grant actions per type with a scope (none, own, all), and field rules hide or lock fields (ADR 0012).
- Passwords and tokens are never written to the audit log or to content exports.
- Hidden fields do not leave the application boundary on public reads (ADR 0040).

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
