# 0037 Content export and projections

- Status: Accepted
- Date: 2026-12-22

## Context

Content must leave the database in a form people and tools can read: a Git history of content, a Hugo
site built from it, and language models that read published text. Each of these needs the same
records, with custom fields included, and none of them may see fields the viewer is not allowed to see.

## Options considered

1. One export per consumer (a Hugo exporter, an LLM exporter). Duplicates the logic and drifts.
2. A canonical export of every record, lossless and deterministic, with projections derived from it.
3. Live API only. Nothing is stored in Git and tools must call the server.

## Decision

Option 2.

**Canonical export.** `umlaut content export` writes one file per record:
`content/<type>/<slug-or-id>.yaml`. Keys are sorted and values are written so that the same content gives
the same bytes. The file holds every field the export actor may read, including custom fields, groups and
blocks as nested values. Relations are written as the target's slug, falling back to its ID. Each file
carries provenance: `revision`, `updated_at`, `locale` and a `content_hash`. Singletons go to
`content/<type>/singleton.yaml`.

**Visibility.** The export uses the same field rules and scopes as the API (ADR 0012). Hidden fields are
not written. Drafts are written only when asked for, and then with a `draft` marker. Secrets, tokens and
password hashes are never part of content.

**Hugo projection.** Derived from the canonical files: `content/<type>/<slug>.md` with the fields in front
matter and the body as Markdown. Localised records use the `<slug>.<lang>.md` form that Hugo reads
natively (ADR 0032). Singletons and lists go to `data/` as JSON or YAML. Media files are copied with
their derivative presets (ADR 0027).

**LLM projection.** A deterministic Markdown view of published content: an optional `/llms.txt` index, and
a per-record Markdown response with YAML front matter for the same record, selected by `Accept:
text/markdown` or a `.md` path. It reads published snapshots only, and carries the same provenance.

**Rich text.** Converted to Markdown from the validated tree (ADR 0030). Until that field exists, a text
field is written as it is.

**Not in this decision.** A Git-only boot mode, a post-publish Git mirror, S3 media storage and an MCP
server. They build on the canonical files, but each needs its own record.

## Consequences

- The canonical files are the lossless record. Hugo and LLM outputs can be regenerated at any time, so
  they need no storage of their own.
- Export depends on field rules (ADR 0012), localisation (ADR 0032) and slug uniqueness; export of
  relations by slug waits for slug claims.
- A webhook on publish (ADR 0035) can trigger an export and a Hugo build, so the static site follows
  publication without a manual step.
- Deterministic output makes Git diffs readable and makes a change visible as a change.
