# ADR 0051: AWS-first serverless positioning

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

The target customers run on AWS and maintain many landing pages, campaign microsites and
brand sites. Today they run them on WordPress, Drupal or Payload. Those systems need servers,
a database, plugins and patching for sites that are mostly static and rarely edited. The cost is
capex, a large attack surface on the public internet, and slower delivery.

ADR 0009 aimed umlaut at full parity with the reference CMS. That scope brings a second CMS
product into the same codebase, with a different audience and a different risk profile, and the
reference product already covers its governed, high-integrity niche. Chasing parity would make
umlaut a weaker copy of it.

## Options considered

1. **Full parity with the reference CMS (ADR 0009).** Same audience, same features, same runtime
   model. Offers no reason to choose umlaut.
2. **A simple self-hosted CMS in the style of Bolt or Supabase.** Easy to run, but the customer
   still operates a server and a database, and the public site still runs on that server.
3. **An AWS-first serverless CMS, one installation per customer account.** Editing runs on
   demand. The public site is static files served from S3 through CloudFront. No visitor reaches
   CMS code or a database.

## Decision

Option 3.

- **Public plane.** Visitors receive only static files: published snapshots and media in S3,
  served by CloudFront. No Lambda and no database sit on the public path. Dynamic features such as
  forms are outside this plane and need their own decision.
- **Editor plane.** The REST API and admin panel run as serverless functions behind WAF and rate
  limits. Editors sign in through OpenID Connect (ADR 0047). The editor plane is the only dynamic
  entry point.
- **Installation.** One installation per customer AWS account. Data, cost and permissions stay with
  the customer. This is not a multi-tenant SaaS.
- **Storage.** The repository interfaces (ADR 0008) keep SQLite as the local and self-hosted
  backend. A DynamoDB backend is a second implementation that must pass the same contract tests.
  The design does not start from DynamoDB.
- **Scope rule.** A feature enters only if it serves landing-page estates, editorial roles and
  static output. Reference-CMS parity is no longer a goal. Each candidate is decided on its own.
- **Not planned:** GraphQL, full-text search over records, and arbitrary filtering of records. Lists
  use the declared access patterns of a follow-up ADR, which will also set cost limits.
- **Other clouds:** deferred. Provider-specific code stays behind the existing interfaces, and no
  other cloud is supported or promised.

## Consequences

- Public attack surface shrinks to the static delivery path. Vulnerabilities in CMS code cannot be
  reached by visitors.
- Idle cost is close to zero. Cost follows requests, storage and transfer.
- The editor plane must be as good as the SaaS products it competes with. Editor experience becomes
  a release criterion, not a later polish step.
- Customers must accept AWS as the platform. The target customers already do.
- Access patterns and cost limits must be decided before a DynamoDB backend is built, because the
  data model follows from them.
- ADR 0009 is superseded in part: its scope is no longer full parity.

## Follow-ups

- ADR: declared access patterns and limits for list reads, for every backend.
- Spike: DynamoDB backend passing the repository contract tests, with measured read and write units
  on AWS.
- Spike: publishing a snapshot to S3 behind CloudFront, with an example static site build.
