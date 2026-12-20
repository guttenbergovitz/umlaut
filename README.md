# umlaut

Early bootstrap. The product scope is not written down yet.

## Requirements

- Go 1.23 or newer
- [Task](https://taskfile.dev) to run the quality gates
- [beads](https://github.com/gastownhall/beads) (`bd`) for issue tracking

## Quality gates

```sh
task check    # formatting, vet, tests with -race, govulncheck
task build    # bin/umlaut
```

`AGENTS.md` describes the workflow for contributors and agents.
