---
title: "API endpoints"
description: "Every route of the v1 REST API, with its method and purpose."
weight: 40
---

All routes are under `/api/v1`. Errors are problem details (see [API errors](../api-errors/)). The
contract is in [`contracts/openapi.yaml`](https://github.com/guttenbergovitz/umlaut/blob/main/contracts/openapi.yaml).

## Records

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/{type}` | list records (cursor-paged) |
| `POST` | `/{type}` | create a draft |
| `GET` | `/{type}/singleton` | read the one record of a singleton type |
| `GET` | `/{type}/options` | choices for relation pickers |
| `GET` | `/{type}/schema` | JSON Schema 2020-12 of the data a record of the type takes |
| `GET` | `/{type}/{id}` | read a record |
| `PUT` | `/{type}/{id}` | update the draft |
| `DELETE` | `/{type}/{id}` | delete a record |
| `POST` | `/{type}/{id}/publish` | publish the draft |
| `POST` | `/{type}/{id}/unpublish` | take the published version down |
| `POST` | `/{type}/{id}/discard` | drop the draft |
| `GET` | `/{type}/{id}/translations/{locale}` | read the draft translation |
| `PUT` | `/{type}/{id}/translations/{locale}` | replace the draft translation |
| `GET` | `/{type}/{id}/revisions` | list revisions |
| `POST` | `/{type}/{id}/revisions/{seq}/restore` | restore a revision as the draft |

## Forms

Served when umlaut starts with `--forms`. No sign-in (see [forms](../../developer-guide/forms/)).

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/forms/{key}` | the form's fields, to render it from |
| `POST` | `/forms/{key}/submissions` | send a submission |

## Sessions and tokens

| Method | Path | Purpose |
| --- | --- | --- |
| `POST` | `/auth/token` | issue an API token |
| `POST` | `/admin/session` | start a browser session |
| `GET` | `/admin/session` | read the current session |
| `DELETE` | `/admin/session` | end the session |
| `DELETE` | `/tokens/{id}` | revoke a token |
| `GET` | `/users/{id}/tokens` | list a user's tokens |

## Users, roles and audit

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/users` | list users |
| `POST` | `/users` | create a user |
| `PUT` | `/users/{id}/role` | set a user's role |
| `PUT` | `/users/{id}/status` | activate or disable a user |
| `GET` | `/roles` | list roles |
| `POST` | `/roles` | create a role |
| `DELETE` | `/roles/{role}` | delete a role |
| `GET` | `/roles/{role}/types/{type}` | read a role's permissions for a type |
| `PUT` | `/roles/{role}/types/{type}/grants/{action}` | set a grant |
| `PUT` | `/roles/{role}/types/{type}/fields/{field}` | set a field rule |
| `GET` | `/audit` | read the audit log (`users.manage`) |

Changes to these routes are listed in the changelog. Routes that are decided but not built are in the
[roadmap](../../roadmap/).
