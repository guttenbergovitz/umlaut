---
title: "Relations"
description: "Link records to other records with a picker that finds them by title, and filter the choices."
weight: 30
aliases:
  - "/guide/relations/"
---

Records point at other records, the way an article points at its author. In the panel the picker finds a record by its title.

**Use this when** a record belongs to, or refers to, another.
**Not here** you need search inside the text of records. Lists read through declared access patterns instead.

A `relation` field points at records of the collection named in `to`.

```yaml
author:
  type: relation
  to: authors
```

In the editor the field is a picker. It offers the first 50 records the viewer may read, in ID order, and typing finds any of them by title ([ADR 0063](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0063-finding-records-by-title-in-the-panel.md)). The API has no text search. The first choices are also on its options route, `GET /api/v1/{type}/options`, which takes a declared `pattern` as a list does.

## Filtering the choices

A relation can limit the choices by equality on a field of the target, so an article only offers authors of its own region (see [ADR 0024](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0024-filtered-relation-choices.md)).

## Creating and editing in place

The picker has a **New** action. It opens the related record's form in a drawer over the article, so the article keeps its unsaved changes (see [ADR 0025](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0025-inline-related-record-editing.md)).
