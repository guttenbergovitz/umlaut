# 0020 Reserved names for admin paths

- Status: Accepted
- Date: 2026-12-22

## Context

The admin panel serves content types at `/admin/{type}`. Some paths are fixed: the assets, the
sign-in pages, the audit log, and the user administration. A content type with one of those names
would be unreachable in the panel, because the fixed path wins.

## Decision

A collection may not use these names: `assets`, `audit`, `login`, `logout`, `users`, `roles`.
The content model loader refuses them with an error that names the collection. Existing models
that use one of them must be renamed before the server starts.

## Consequences

- A model that needs one of these names must pick another, such as `articles-admin`.
- The list is short and fixed. A new fixed admin path adds its name here in the same change.
- The REST API is not affected: it serves `/api/v1/{type}` and has no fixed names there.
