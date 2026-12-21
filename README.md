# umlaut

A headless content management system written in Go. This repository holds the
proof of concept: a content model in YAML, validation, drafts and publishing, and a
REST API. It does not persist data yet.

## Run the proof of concept

```sh
task build
export UMLAUT_ADMIN_TOKEN=change-me
bin/umlaut serve --schema contracts/content-types.example.yaml --addr 127.0.0.1:3000
```

```sh
# create a draft (admin token required)
curl -X POST localhost:3000/api/v1/articles \
  -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Hello"}'

# publish it (admin token required), then read it without a token
curl -X POST localhost:3000/api/v1/articles/00000001/publish -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN"
curl localhost:3000/api/v1/articles/00000001
```

Without `UMLAUT_ADMIN_TOKEN`, writes are disabled.

## Limits of the proof of concept

- The store is in memory. Data is lost when the process stops (ADR 0005).
- One shared admin token. There are no user accounts, roles or sessions.
- No GraphQL, no editor interface, no media, no scheduling, no review workflow.

## Quality gates

Install the linter once, globally, at the version the Taskfile pins:

```sh
task tools:install    # puts golangci-lint in GOBIN (usually ~/go/bin)
```

```sh
task check    # formatting, vet, golangci-lint, tests with -race, govulncheck
```

## Documentation

- `documentation/`: decisions (ADRs), architecture, guides and reference.
- `contracts/`: the content model format and the API response shape. Tests read them.
- `AGENTS.md`: the workflow for contributors and agents: contract first, test first,
  branches, commits.
