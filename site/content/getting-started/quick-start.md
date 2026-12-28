---
title: "Quick start"
description: "Start umlaut with the example model, create and publish a record, and turn the published snapshot into HTML."
weight: 20
---

This walkthrough publishes a record into a local snapshot directory and then builds static HTML from
those files — with the umlaut server stopped, to prove visitors do not need it. Build `bin/umlaut` first
with `task build` ([install](../install/)).

## 1. Start the server with a snapshot directory

```sh
export UMLAUT_ADMIN_TOKEN="local-dev-token-0123456789abcdef0123"
export UMLAUT_ADMIN_USERNAME=root
export UMLAUT_ADMIN_PASSWORD=local-dev-password
bin/umlaut serve \
  --schema contracts/content-types.example.yaml \
  --db /tmp/umlaut-quickstart/umlaut.db \
  --snapshot-dir /tmp/umlaut-quickstart/snapshot \
  --addr 127.0.0.1:3000
```

Without `UMLAUT_ADMIN_TOKEN` REST writes are disabled; the admin panel uses your login session and does not use the token. For durable local runs use a directory you choose instead of `/tmp`.

## 2. Sign in and explore in the browser (or use curl below)

Open <http://127.0.0.1:3000/admin/login> and sign in as `root`. You will see **Articles**, **Authors**, **Settings** and **Media**. You can do the next steps in the panel (create a draft, **Save**, **Publish**) or with the API calls below.

## 3. Create and publish a record over REST

```sh
curl -s -X POST localhost:3000/api/v1/articles \
  -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN" -H 'Content-Type: application/json' \
  -d '{"title":"Hello static site","body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Published without a database on the public path."}]}]}}'
```

The answer is HTTP `201` with header `ETag: "1"` and a JSON body like:

```json
{"id":"bb965d4148a4b83331098377ca865eb5","type":"articles","published":false,"data":{"stars":3,"title":"Hello static site","body":{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":"Published without a database on the public path."}]}]}}}
```

`stars: 3` comes from the model's `default: 3`. IDs are generated hex strings, so yours will differ. Publish it and read it as an anonymous visitor would (no token):

```sh
ID=paste-the-id-here
curl -s -X POST localhost:3000/api/v1/articles/$ID/publish \
  -H "Authorization: Bearer $UMLAUT_ADMIN_TOKEN"
curl -s localhost:3000/api/v1/articles/$ID
```

A public read returns `"published":true` with the `live` data. If you now edit the draft with `PUT`, the public read still returns the last published version until you publish again.

## 4. Look at the published snapshot files

Publishing synchronously wrote objects into `/tmp/umlaut-quickstart/snapshot`:

```
/tmp/umlaut-quickstart/snapshot/
├── manifest.json
├── llms.txt
├── articles/
│   ├── index.json
│   ├── bb965d….json
│   └── bb965d….md
├── authors/
│   └── index.json
├── media/
│   └── index.json
└── settings/
    └── index.json
```

(Per-type `index.json` files are created even for types with zero published records; those have `"count": 0` and empty `ids`.)

- `manifest.json` lists the types with an index (`articles`, `authors`, `media`, `settings`) and `generated_at`.
- `articles/index.json` is `{"type":"articles","count":1,"ids":["…"]}` — IDs in ascending order.
- `articles/<id>.json` holds `{"id","type","data"}` for one published record.
- `articles/<id>.md` is a simple Markdown rendition with timestamps; `llms.txt` links the per-type indexes.

Unpublished draft edits never change these files until the next publish. Draft-only records are absent from the snapshot.

## 5. Build static HTML and stop umlaut

Press **Ctrl-C** in the server terminal (or stop `serve`), then run the example reader against the files alone:

```sh
go run ./examples/static-site \
  -snapshot /tmp/umlaut-quickstart/snapshot \
  -out /tmp/umlaut-quickstart/site
python3 -m http.server 8080 --directory /tmp/umlaut-quickstart/site
```

Open <http://localhost:8080/>. It serves HTML pages without umlaut running and without a database.

`examples/static-site` is deliberately a **minimal format reader**: it lists each record's fields as a simple definition list. Your real site — with your layout, components for each block type, styling and URL structure — belongs in your static site generator project. See [Build a site with umlaut](../../developer-guide/building-a-site/) for the exact snapshot and JSON formats and how to wire them into Astro, Hugo or another generator, and [Deploying umlaut](../deploying/) for running umlaut itself in production.
