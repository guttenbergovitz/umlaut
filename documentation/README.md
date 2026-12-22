# Documentation

Human-readable documentation lives here. Machine-readable contracts live in
`contracts/` and are the source the tests check against.

| Folder | Holds | Changes when |
| --- | --- | --- |
| `adr/` | Decision records: one decision per file, numbered | A decision is made or replaced |
| `architecture/` | How the system is built now: components, data flow, boundaries | The structure changes |
| `product/` | Scope, users, what the product leaves out | The scope changes |
| `guides/` | Tasks a reader performs: install, run, deploy, back up | A procedure changes |
| `reference/` | Lookup material: CLI flags, environment variables, error codes | A flag, variable or code changes |
| `research/` | Spikes and comparisons, with the date and the question | Never edited after the conclusion; add a new note instead |

## Rules

- A decision that changes structure, dependencies, data, API or operations gets an
  ADR before the implementation. See `adr/README.md`.
- Describe what is true now in `architecture/` and `reference/`. Describe why a
  choice was made in `adr/`.
- Do not write progress reports in these folders. Track work in beads.
- Do not link to internal tools or private repositories from published pages.

- `architecture/overview.md`: the layers, the packages, the request paths and the testing layers.
