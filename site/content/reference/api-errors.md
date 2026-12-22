---
title: "API errors"
description: "The problem format of every error the API returns."
weight: 20
---

Every error is an [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem, with the content type `application/problem+json` (see [ADR 0023](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0023-problem-details-for-errors.md)).

```json
{
  "type": "urn:umlaut:problem:unauthorised",
  "title": "Unauthorised",
  "status": 401
}
```

The `type` is a URN under `urn:umlaut:problem:`. Clients should match on `type`, not on `title`. Examples: `urn:umlaut:problem:unauthorised`, `urn:umlaut:problem:invalid-record`.
