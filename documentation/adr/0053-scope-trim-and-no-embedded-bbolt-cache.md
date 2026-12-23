# ADR 0053: Scope trim under AWS-first positioning and no embedded bbolt cache

- **Status:** Accepted
- **Date:** 2026-12-23

## Context

`documentation/product/parity.md` started under ADR 0009 as a full-parity inventory against the
reference CMS (`seder`). After ADR 0051 (AWS-first serverless positioning, static public plane in
S3 + CloudFront, one installation per AWS account) and ADR 0052 (declared access patterns, no
`Scan`, bounded cost), carrying the full reference backlog creates two problems:

1. The roadmap progress count includes features that actively contradict the AWS-first model
   (for example legacy public HTML routes, full-text search, arbitrary filtering, and maintaining
   PostgreSQL and MariaDB backends alongside SQLite and DynamoDB).
2. Contributors also asked whether embedding `bbolt` as an operational cache inside the editor
   plane would reduce DynamoDB read costs enough to justify a third storage engine.

## Options considered

### Scope options

#### Option A: Keep the full reference-CMS parity checklist

- Benefits: Single long-term target inherited from ADR 0009.
- Costs and risks: Misleading progress metrics, wasted effort on features that conflict with
  static delivery and DynamoDB cost bounds, and a large maintenance surface.

#### Option B: Trim the backlog into in-scope, out-of-scope, and conditional groups (chosen)

- Benefits: Aligns `parity.md` and the roadmap directly with ADR 0051 and ADR 0052. Keeps
  high-value editorial features while deferring serverless-sensitive integrations to separate ADRs.
- Costs and risks: Some reference-CMS features will intentionally never exist in umlaut unless
  a later ADR reopens them.

### Embedded `bbolt` operational cache options

#### Option C: Embed `bbolt` alongside DynamoDB in the editor plane

- Benefits: Fast local B+tree reads inside a single long-lived process.
- Costs and risks: On AWS Lambda, `/tmp` is ephemeral and not shared across concurrent execution
  environments, so instances drift out of sync and cold starts lose the cache. Sharing `bbolt`
  over EFS introduces fragile `mmap`/locking semantics and fixed operational cost. Warming it
  from S3 adds latency and S3 GET/PUT cost. In single-process deployments umlaut already has
  SQLite, so `bbolt` would be a third storage engine to maintain.

#### Option D: Do not embed `bbolt`; measure DynamoDB first and use stdlib TTL caching if needed (chosen)

- Benefits: Zero extra storage engines, zero cross-instance cache coherence failure modes.
  Public traffic generates zero DynamoDB read/write units because it hits S3 + CloudFront.
  Human-paced editorial traffic on on-demand billing costs pennies per month.
- Costs and risks: If a future workload generates unexpectedly heavy repeated metadata reads in
  the admin plane, a small bounded in-memory TTL cache (and HTTP `ETag`/`Cache-Control`) will be
  added based on measured AWS RCU/WCU.

## Decision

1. **Product scope (Option B).** Classify the remaining capabilities from the reference CMS into
   three groups:

   **In scope (fits landing pages, editorial UX, and AWS-first):**
   - Structured rich text and an SEO metadata preset.
   - `image` and `file` reference fields with inline upload and picker inside the editor.
   - Localisation with per-type policies (snapshot JSON output maps cleanly to localised builds).
   - `first_published_at` and `last_published_at` timestamps, soft delete (Trash), and signed
     preview URLs.
   - Completing the admin UX: field labels, help text, editor visibility, and UI screens for
     users, roles, and sessions.
   - Completing the AWS serverless runtime: wiring `dynamostore`, `s3store`, and `snapshot` into
     a deployable setup (Lambda/IaC), moving in-memory auth/OIDC flow state and rate limits out
     of process RAM, adding a health endpoint, and measuring RCU/WCU on real AWS.
   - Static `llms.txt` / Markdown output generated alongside the public snapshot.

   **Out of scope (contradicts ADR 0051 / ADR 0052 or adds bloat without clear value):**
   - GraphQL (`/graphql`).
   - Full-text search (`FTS5` / `tsvector`) and arbitrary `filter`/`sort` over records.
   - PostgreSQL and MariaDB storage backends.
   - Legacy public HTML routes (`/{type}/{id}`).
   - Complex multi-file data migrators with lease-fenced locks and full-store `verify` suites.
   - Niche field types (`location` with geocoding, Mastodon oEmbed, complex tables, video
     embeds) unless a concrete customer need justifies an ADR.

   **Conditional (each requires its own ADR before implementation):**
   - Forms and SMTP notifications: public `POST` submissions break a purely static public plane
     and should run as a separate micro-Lambda + API Gateway + SES/SQS rather than inside the
     editor plane.
   - Webhooks: prefer publishing events to EventBridge/SQS rather than running a SQL outbox
     worker loop.
   - Scheduled publication and expiry: use an external schedule (such as EventBridge Scheduler)
     rather than a background loop in the editor process.
   - MCP server (`/mcp`): consider only after rich text, the snapshot contract, and the AWS
     runtime settle.

2. **No embedded `bbolt` cache (Option D).** Do not add `bbolt` to the editor plane. Measure
   actual DynamoDB RCU/WCU on AWS first. Where read-heavy metadata justifies caching, use a
   small, bounded in-memory TTL cache in the standard library plus HTTP `ETag`/`Cache-Control`.
   Revisit only if measured AWS billing shows significant editor-plane DynamoDB read cost.

## Consequences

- `documentation/product/parity.md` removes out-of-scope items from the numbered checklists,
  moves conditional items into their own unnumbered section, and adds the missing AWS-first
  items so `site/data/progress.yaml` reflects the real product target.
- No `bbolt` dependency is added to `go.mod`.
- Follow-up work is tracked in beads: AWS RCU/WCU measurement, externalising in-memory
  OIDC/rate-limit state for multi-instance Lambda, and completing the admin user/role screens.
