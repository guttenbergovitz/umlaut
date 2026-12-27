---
title: "Quick start"
description: "Run umlaut with the example content model, sign in and publish a record."
weight: 20
---

To click through everything without setting anything up, with Docker: `task demo:up` (see
[testing](../../developer/testing/)).

This starts a server with the example model in `contracts/content-types.example.yaml`, an administrator account and an API token for writes.

```sh
export UMLAUT_ADMIN_TOKEN=change-me          # bearer token for REST writes
export UMLAUT_ADMIN_USERNAME=root            # first administrator, created once
export UMLAUT_ADMIN_PASSWORD=change-me-too   # use a real secret, and keep it out of shell history
bin/umlaut serve --schema contracts/content-types.example.yaml --db umlaut.db --addr 127.0.0.1:3000
```

Open <http://127.0.0.1:3000/admin/login> and sign in as the administrator.

Create a draft through the API, publish it, then read it without a token:

```sh
curl -X POST localhost:3000/api/v1/articles \
  -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Hello"}'

ID=...   # the "id" the create request answered with
curl -X POST localhost:3000/api/v1/articles/$ID/publish -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN"
curl localhost:3000/api/v1/articles/$ID
```

Without `--db`, records live in memory and are lost when the process stops. Without `UMLAUT_ADMIN_TOKEN`, REST writes are disabled. The admin panel does not use the token.
