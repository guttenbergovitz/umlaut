---
title: "Content model"
description: "29 of 32 done."
weight: 10
---

<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->


- [x] Collections defined in YAML, strictly parsed
- [x] Text, textarea, number, boolean fields
- [x] Select field with a fixed option list
- [x] Date, datetime (UTC only) and slug fields
- [x] Repeatable fields holding a list of plain values of one field type, with max_items
- [x] Repeatable collection fields with ordered nested entries (one level, objects), with max_items
- [x] Typed block fields (ordered blocks, each with its own fields; one level, no nested blocks)
- [x] Relation fields with declared target types (single or multiple references, checked on write)
- [x] Filtered choices in relation pickers (equality filter on a relation, checked on save and in pickers; ADR 0024)
- [x] Inline creation and editing of related records for single choices, in the drawer (ADR 0025); multiple choices still create inside the form
- [x] Refuse deletion of a record that is referenced (409, names the first blocker)
- [x] Singleton records (for example site settings): at most one record, atomic create, GET /api/v1/{type}/singleton
- [x] Taxonomies and optional hierarchical vocabularies, assigned through relations (flat and hierarchical; loops refused)
- [x] Record labels: collection label as a field or {field} pattern, then title, name, ID
- [x] Reference pickers and list labels over an options route (up to 50 matches, by label or ID)
- [x] Field labels, help text and editor visibility
- [x] Field defaults and placement via editor tabs and named collapsible sections (v0.41, ADR 0061, ADR 0066)
- [x] Labels and written field order inside blocks and groups
- [x] Images, files and relations inside blocks and groups
- [x] Block editing: add by type, collapse, duplicate and reorder
- [x] Validation errors and required marks at the field
- [x] Single groups and editor tabs
- [x] Named and collapsible sections inside a tab
- [x] Integer, e-mail, URL and multiple-select fields
- [x] Slug generation from a source field (ASCII words; suffix -2, -3 on collision; explicit slugs kept)
- [x] Slug uniqueness, enforced by storage
- [x] Schema change gate for breaking changes on SQLite and DynamoDB (ADR 0010, ADR 0071 — DynamoDB baseline in identity table, `--accept-schema-change` / `UMLAUT_ACCEPT_SCHEMA_CHANGE` override, baseline saved after successful startup)
- [x] Explicit non-HTTP provisioning CLI `umlaut schema apply` and `umlaut schema reconcile` (ADR 0071): creates tables, adds missing GSIs sequentially with ACTIVE waits and key backfill on existing items, runs schema gate before baseline save, rebuilds public snapshot and slug claims under installation write lock without starting an HTTP server
- [ ] Schema split across several files
- [x] Reusable content components: a record chosen in a block (ADR 0079)
- [ ] Integration data fields and configuration constants
- [ ] Opt-in schema editing in development
