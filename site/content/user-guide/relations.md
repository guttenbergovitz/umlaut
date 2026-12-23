---
title: "Relations"
description: "Link records to other records with a picker that finds them by ID, and filter the choices."
weight: 30
aliases:
  - "/guide/relations/"
---

Records point at other records, the way an article points at its author. The picker finds a record by its ID and offers the first 50 choices. It does not search text.

**Use this when** a record belongs to, or refers to, another.
**Not here** you need text search across records. Lists read through declared access patterns instead.

A `relation` field points at records of the collection named in `to`.

```yaml
author:
  type: relation
  to: authors
```

In the editor the field is a picker. It offers the first 50 records the viewer may read, in ID order, and finds one record by its ID; there is no text search over records (ADR 0052). The same lookup is the API's options route, `GET /api/v1/{type}/options`, which takes a declared `pattern` as a list does.

## Filtering the choices

A relation can limit the choices by equality on a field of the target, so an article only offers authors of its own region (see [ADR 0024](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0024-filtered-relation-choices.md)).

## Creating and editing in place

The picker has a **New** action. It opens the related record's form in a drawer over the article, so the article keeps its unsaved changes (see [ADR 0025](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0025-inline-related-record-editing.md)).
