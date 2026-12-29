# 0035 Webhooks and delivery history

- Status: Superseded in part by 0074
- Date: 2026-12-22

## Context

External systems need to know when content changes: a rebuild of a static site, a cache purge, a
notification. Webhooks deliver those events. Administrators need to see whether deliveries worked, without
the risks of showing secrets or replaying messages by accident.

## Options considered

1. Polling by consumers only. Simple, but slow and wasteful for small changes.
2. Webhooks managed in the administration panel. Convenient, but every change to a target is an
   administrative action that needs its own audit and review.
3. Webhooks defined in configuration, delivered asynchronously with signed bodies, and a read-only delivery
   history in the panel.

## Decision

Option 3.

- Webhooks are defined in configuration, not in the panel. Each has a name, a target URL and a secret.
- The server sends an HTTP `POST` on content events. Delivery is asynchronous and best-effort, with a limited
  number of retries. Each body is signed with the webhook's secret.
- A history page lists the 100 most recent deliveries: time, webhook name, event, status, attempts and the
  last error. Users who may manage users can open it.
- The body, the signature and the target URL are never shown. Any URL inside an error message is replaced
  with `[url]`.
- Retry and replay are not offered in the panel. A replay would send the same signed body again, so
  duplicates need their own decision. A programmatic endpoint for the history waits for a named need and its
  own ADR.

## Consequences

- Operators can check that a rebuild was triggered without reading secrets.
- Retries happen automatically; receivers must tolerate a repeated event.
