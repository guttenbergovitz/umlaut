---
title: "Relations"
description: "Link records to other records, choose them with a search picker and create them inline."
weight: 30
---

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
