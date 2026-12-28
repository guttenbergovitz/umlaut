<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="documentation/brand/umlaut-mark-dark.svg">
    <img src="documentation/brand/umlaut-mark-light.svg" alt="" width="96" height="96">
  </picture>
</p>

# umlaut

A headless content management system written in Go. It has a content model in YAML,
validation, drafts and publishing, approval before publication, revisions, users with roles and field rules,
localisation, media library, public forms, a REST API, and a browser admin panel. Records persist in
SQLite when you pass `--db` or in DynamoDB when you pass `--dynamodb-prefix`.

Umlaut is aimed at teams that run many landing pages and small sites on AWS. The public site is
static files; the editor runs only when someone edits (see ADR 0051).

Which parts of the product exist and which do not is tracked in
`documentation/product/parity.md`.

## Run it

```sh
task build
export UMLAUT_ADMIN_TOKEN=change-me          # bearer token for the REST API writes
export UMLAUT_ADMIN_USERNAME=root            # first administrator, created once
export UMLAUT_ADMIN_PASSWORD=change-me-too   # example only: use a real secret, and keep it out of shell history
bin/umlaut serve --schema contracts/content-types.example.yaml --db umlaut.db --addr 127.0.0.1:3000
```

Open `http://127.0.0.1:3000/admin/login` and sign in with the administrator account.

Without `--db`, records live in memory and are lost when the process stops.
Without `UMLAUT_ADMIN_TOKEN`, REST API writes are disabled. The admin panel does not use the token.

`serve` flags: `--schema` (required), `--addr`, `--db`, `--accept-schema-change` (start even when
the model has breaking changes; see ADR 0010). `UMLAUT_TRUSTED_PROXIES` lists proxy addresses whose
forwarded client IP is trusted for sign-in rate limits and whose forwarded `https` protocol marks session
cookies `Secure`.
`UMLAUT_CATALOGUE=1` serves the development component catalogue at `/dev/catalogue`, with
`?theme=royal|dark|light`. It reads no content and is off by default.

## REST API

```sh
# create a draft (admin token required)
curl -X POST localhost:3000/api/v1/articles \
  -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Hello"}'

# publish it (admin token required), then read it without a token
curl -X POST localhost:3000/api/v1/articles/00000001/publish -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN"
curl localhost:3000/api/v1/articles/00000001
```

## Administrator tools

Reset a password from the command line. It reads the new password from stdin and ends that
account's sessions and tokens:

```sh
read -s NEW_PASSWORD && printf '%s\n' "$NEW_PASSWORD" | bin/umlaut admin reset-password --db umlaut.db --login root --password-stdin
```

`bin/umlaut --version` prints the release version.

## Status

umlaut is pre-1.0. The API and the content model may still change. The order of work and current priorities
are in [documentation/product/roadmap.md](documentation/product/roadmap.md); public per-area progress is in
the [roadmap](https://guttenbergovitz.github.io/umlaut/roadmap/). At this point 107 of 140
features in the parity list are done (`site/data/progress.yaml`). The latest tagged release is v0.51.0; see
[CHANGELOG.md](CHANGELOG.md).

## Try it in containers

```sh
task demo:up      # panel on http://localhost:8088/admin/ (demo / demo-password-local), mail on :8025
task demo:prune   # remove it all
```

It runs on LocalStack with its own content model and a few sample records (`docker/demo/`), and is for trying out only.

## Not yet built

Navigation menus managed as content, scheduling and webhooks (unscheduled or deferred), and a deployment
that has run on real AWS (templates are written and tested locally on LocalStack only). Public media on the
static snapshot plane and incremental snapshot publishing are Proposed in ADRs 0069–0070; DynamoDB schema
gate/provisioning and Lambda WAF/secrets/OIDC/forms topology in ADRs 0071–0072 — all four await owner
acceptance. AI assistant and MCP server are deferred unless a new ADR accepts them.
See `documentation/product/parity.md` and `documentation/product/roadmap.md`.

## Quality gates

Install the linter once, globally, at the version the Taskfile pins:

```sh
task tools:install    # puts golangci-lint in GOBIN (usually ~/go/bin)
```

```sh
task check    # formatting, vet, golangci-lint, tests with -race, govulncheck
```

## Documentation

- Published: <https://guttenbergovitz.github.io/umlaut/>, the user and developer documentation.
- `site/`: the source of that site, built with Hugo (`task docs:build`, `task docs:serve`).
- `documentation/`: decisions (ADRs), architecture and product notes.
- `contracts/`: the content model format and the API response shape. Tests read them.
- `AGENTS.md`: the workflow for contributors and agents: contract first, test first,
  branches, commits.
