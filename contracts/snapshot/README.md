# Published snapshot contract (ADR 0075)

These files define the format of the public snapshot written by `internal/snapshot` when a model is
configured (`snapshot.WithModel`, as in `serve`).

| File | Describes | Snapshot path |
| --- | --- | --- |
| `manifest.schema.json` | `manifest.json` | `manifest.json` (`snapshot_version` = 1, `generated_at`, sorted `types`) |
| `index.schema.json` | per-type index | `<type>/index.json` (`type`, `count`, `ids` sorted by ID) |
| `record.schema.json` | record JSON | `<type>/<id>.json` and `<type>/<locale>/<id>.json` (`locale` key present only on locale objects) |

`menu.example.json` is a record with a `menu` field (ADR 0077).

Rules:
- `data` holds published field values (`live`). It never contains draft edits or role-hidden fields.
- `html` (optional, omitted when there are no rich-text values) maps rich-text field paths to sanitised
  HTML from `richtext.RenderHTML`: top-level `body` -> `"body"`, single group field -> `"group.field"`,
  repeatable group or block item -> `"items.0.field"` (0-based index into the array in `data`).
- `manifest.json` `snapshot_version` is an integer (currently `1`). Breaking format changes increment
  it and go through an ADR. Additive changes to `data` come from the content model itself.

Golden `*.example.json` files are asserted against real publisher output and validated against these
schemas by Go tests in `internal/snapshot`. To regenerate goldens after an accepted contract change:
`UMLAUT_UPDATE_SNAPSHOT_GOLDEN=1 go test ./internal/snapshot -run TestContract_GoldenExamples` (review the
git diff and commit the golden update in the contract change).
