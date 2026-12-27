# 0065 A video field

- Status: Accepted
- Date: 2026-12-27

## Context

Rich text takes YouTube and Vimeo videos (ADR 0062). A content type cannot declare one film as a field of its
own, such as an article's trailer; a `url` field takes any address and shows nothing of it. ADR 0062 left the
video field out. The owner has now asked for it.

## Options considered

1. Keep a `url` field. No check that it is a video, no title, no picture.
2. A `video` field holding the address, parsed by each site. Every consumer repeats the parsing.
3. A `video` field holding what the `embed` node in rich text holds.

## Decision

Option 3. A value of a `video` field is an object with `provider` (`youtube` or `vimeo`), `id`, `hash` for unlisted
Vimeo videos, and the `title` and `thumbnail` the provider gave. It is checked by the same rules as the node, with
the same lookup and limits (ADR 0031). Maps and JSON fields stay out.

## Consequences

- No new storage and no new outbound address: the value is a JSON object like a group's.
- A write through the API sends the object; the server does not fetch a title for it.
