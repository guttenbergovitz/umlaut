# 0022 API versioning and deprecation

- Status: Accepted
- Date: 2026-12-22

## Context

Clients and integrations live longer than a release. Umlaut is pre-1.0 (v0.3.0), but its REST
routes are already under `/api/v1`, so the version in the path has to mean something before
other consumers depend on it. The team needs a rule for what changes are allowed inside a
version, how a feature is retired, and how clients are told.

## Options considered

### Option A: Version in the path, additive changes within a major version

- Benefits: visible in every URL, easy to route and document, works with caches and proxies.
- Costs and risks: a new major version duplicates routes, so both must be maintained for the
  deprecation window.

### Option B: Version in a header or media type

- Benefits: URLs stay the same across versions.
- Costs and risks: hidden from browsers and simple HTTP clients, harder to cache and to debug.

## Decision

**Option A.** The rules are:

1. **Major version in the path.** Routes live under `/api/v1`. A breaking change needs `/api/v2`.
   The old major version stays available for at least the deprecation window below.
2. **Additive changes stay in the same major version.** New endpoints, new optional request
   fields, new response fields and new enum values are not breaking, provided clients are told to
   ignore unknown fields. Removing or renaming a field, changing a type, tightening validation or
   changing a status code is breaking.
3. **Deprecation signals.** A deprecated route or field answers with `Deprecation` (RFC 9745) and,
   when a removal date is known, `Sunset` (RFC 8594) headers, and the OpenAPI operation is marked
   `deprecated: true`.
4. **Window.** A deprecated route stays for at least 6 months after the first release that
   deprecates it, and for longer when the release notes name a later sunset date.
5. **Document version.** `info.version` in `contracts/openapi.yaml` follows semantic versioning.
   The changelog in `documentation/reference/api.md` lists each change under its version.

## Consequences

- A change to a response shape needs a changelog entry, and a breaking change needs a new major
  version or an ADR that explains why it is not breaking.
- The deprecation headers are not implemented yet. They are tracked as an issue.
- Until `v1.0.0`, the same rules apply, but the team may still make breaking changes in a minor
  release, and says so in the release notes.
