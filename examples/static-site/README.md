# Static site from a public snapshot

An example client of umlaut's public snapshot. It is not part of the product: umlaut is headless and
serves no pages. This program reads the files umlaut writes for public readers and writes plain HTML,
so any static host or CDN can serve the result.

    go run ./examples/static-site -snapshot DIR -out SITE_DIR

`DIR` is what `umlaut serve --snapshot-dir` writes (or a copy of an S3 prefix). The program reads only
`manifest.json`, `<type>/index.json` and `<type>/<id>.json`. It never calls the API and never opens a database.

Output: a home page, one list page per type, and one page per published record. Values are escaped.
