# 0036 Full-text search

- Status: Superseded in part by 0051 (not planned)
- Date: 2026-12-22

## Context

Editors and public pages need to find records by their words. A separate search service adds a second
store to keep in sync. The database already holds the text.

## Options considered

1. An external search engine. Strong features, but a second system to run, back up and keep in step.
2. A scan of all records on each query. Correct, but slow beyond small content sets.
3. The database's own full-text index, derived from the content model, updated with each save.

## Decision

Option 3.

- A field opts in with `searchable: true`. A rich text field can be searchable too; its text is indexed,
  not its markup.
- The index is derived from the stored records and merged with localised overlays (ADR 0032), with one
  entry per record and locale.
- The engine is the one the storage backend provides: SQLite's FTS5 first; PostgreSQL's full-text search
  when that backend exists (ADR 0008).
- Queries take a `search` parameter on lists in REST and GraphQL. Results carry a relevance rank, and a
  record appears only if the viewer may read it.

## Consequences

- No second system to run. Search depends on the storage backend, so each backend implements the same
  query contract.
- A change to the searchable fields needs a re-index. How it runs is decided with the storage increment.
- Search quality is that of the database's ranking, adequate for a content site, not a search product.
