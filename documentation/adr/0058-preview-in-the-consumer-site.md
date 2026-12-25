# 0058 Preview in the consumer site

- Status: Accepted
- Date: 2026-12-25

## Context

umlaut renders no public pages. The preview token (ADR 0053) lets a frontend read a draft, but the
panel links to the JSON route, because it does not know the address of the site.

## Options considered

1. **One server-wide address template.** Enough for one site, not for types with different routes.
2. **A template per type in the content model, with a server-wide fallback.**
3. **Render a preview in umlaut.** A second renderer that does not match the site.

## Decision

Option 2, as in the reference CMS. A collection may declare `preview_url`, and `UMLAUT_PREVIEW_URL` is
the fallback. Both take `{token}`, `{type}`, `{id}` and `{locale}`, percent-encoded. The panel mints a
token when the editor follows the link and redirects. Without a template it keeps the JSON link.

## Consequences

- The content model gains a key; the contract and the schema gate must know it.
- The frontend has to implement a preview route. The example static site shows how.
