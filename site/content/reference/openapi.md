---
title: "API contract"
description: "Where the OpenAPI document lives, how it is checked and how versions change."
weight: 30
---

The contract is [`contracts/openapi.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/contracts/openapi.yaml): OpenAPI 3.1 with JSON Schema 2020-12 for the record schemas. Tests load the document, check every route against it and check responses against it. A route missing from the contract, or a response that does not match it, fails the build.

The content-type format is a separate contract, `contracts/content-types.example.yaml` (see [the content model](../../developer-guide/content-model/)).

Versioning and deprecation follow [ADR 0022](https://github.com/guttenbergovitz/umlaut/blob/main/documentation/adr/0022-api-versioning-and-deprecation.md).
