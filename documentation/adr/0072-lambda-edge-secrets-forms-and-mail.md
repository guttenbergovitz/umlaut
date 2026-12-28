# ADR 0072: Lambda edge protection, secrets, public forms and mail transport

- **Status:** Proposed
- **Date:** 2026-12-28

This proposal hardens the runtime decided in ADR 0051, narrows one implicit scope exception of
ADR 0059 (public forms) and amends ADR 0051's "behind WAF" consequence with concrete topology
and its fixed cost. It takes effect only when the owner changes the status to `Accepted`
(decision gate `umlaut-6ow`; implementation task `umlaut-ic8.5`). Evidence is in
`documentation/research/0002-architecture-and-roadmap-review-2026-12-28.md`.

## Context

`deploy/lambda.yaml` exposes a Lambda Function URL with `AuthType: NONE` and IAM permission
`Principal: "*"` straight to the internet. There is no WAF, although ADR 0051 states the editor
plane runs behind WAF and rate limits. AWS WAF does not attach directly to Lambda Function URLs;
it attaches to CloudFront, Application Load Balancer or API Gateway REST API stages.

Secrets (`AdminPassword`, `SmtpUrl` which embeds a password, `TotpKey`, `PreviewSecret`,
`AdminToken`) are plain CloudFormation string parameters placed into Lambda environment
variables, with no Secrets Manager wiring. OIDC environment variables read by
`internal/oidc/config.go` (`UMLAUT_OIDC_ISSUER_URL`, `UMLAUT_OIDC_CLIENT_ID`,
`UMLAUT_OIDC_CLIENT_SECRET`, `UMLAUT_OIDC_REDIRECT_URL`, `UMLAUT_OIDC_AUTO_PROVISION`,
`UMLAUT_OIDC_DEFAULT_ROLE`) are not passed by the template at all, so default production auth
falls back to local passwords even though ADR 0051 makes OIDC the editor sign-in path.

ADR 0059 put anonymous public form `POST` endpoints in the same server (and therefore the same
Function URL on AWS) as the admin panel and editor API. That is a real exception to ADR 0051's
"no visitor reaches CMS code" rule, currently implicit.

Mail goes through `internal/smtpmail` (SMTP URL). On Lambda an SMTP server reachable only over a
private VPC would require attaching Lambda to a VPC plus NAT Gateway (fixed hourly cost that
breaks near-zero idle cost), and outbound TCP port 25 is restricted on Lambda (587/465 work to
public SMTP endpoints; `deploy/lambda.yaml` currently sets no `VpcConfig`, so Lambda has internet
egress without NAT). Password reset mail is sent in a goroutine after the HTTP response
(`internal/admin/reset.go:74`, bead `umlaut-02c`), which Lambda can freeze before delivery.

## Options considered

### Edge ingress

#### Option A: CloudFront + AWS WAF in front of the Function URL, with origin-secret verification

Add a second CloudFront distribution (or reuse one front-door distribution with separate cache
behaviours/hostnames) pointing at the Lambda Function URL origin, attach an AWS WAF WebACL
(rate-limit rule plus AWS managed core rule set, tightening login and forms POST paths), inject
a secret custom origin header via CloudFront Origin Custom Headers (or a CloudFront Function),
and require that header in `behindFunctionURL` middleware. CloudFront caches static admin
assets conservatively or bypasses cache (`CachingDisabled` for panel HTML/API) while still
terminating TLS and enforcing WAF.

- Benefits: WAF protection as ADR 0051 intended, AWS-managed TLS and DDoS absorption; middleware
  check means direct calls to the raw Function URL without the secret header get 403, so the
  WAF cannot be bypassed. No ALB hourly cost.
- Costs and risks: **WAF has a fixed monthly cost** (WebACL base fee on the order of ~$5/month
  plus per-rule and per-request charges) — non-zero idle cost that the owner must explicitly
  accept against ADR 0051's near-zero idle cost goal. Extra CloudFront stack/resource to deploy
  and ~10–20 minutes DNS/TLS propagation on first deploy.

#### Option B: API Gateway REST API + WAF

Put a regional API Gateway REST endpoint in front of the Lambda with WAF attached.

- Benefits: native WAF integration without CloudFront origin header tricks.
- Costs and risks: still pays WAF fixed monthly fees plus API Gateway request charges; REST API
  request limits (10 MB payload, 29 s integration timeout — shorter than Lambda's 30 s, cutting
  close to the 60 s write lock assumptions) and payload encoding/body size limits complicate
  media uploads compared with the current Lambda Web Adapter setup.

#### Option C: Skip WAF for the first milestone, rely on app rate limits and OIDC

- Benefits: lowest fixed monthly cost.
- Costs and risks: leaves brute-force, scraping and form-spam mitigation entirely to application
  code and DynamoDB rate-limit items on an anonymous public Function URL; contradicts ADR 0051's
  explicit WAF statement unless ADR 0051 is amended.

### Mail on Lambda

- **SES v2 API over HTTPS 443 with IAM permissions:** add `aws-sdk-go-v2/service/sesv2` and a
  narrow mailer implementation alongside `smtpmail` selected by config (e.g. `UMLAUT_SES_REGION`
  or SES URL scheme). No SMTP password secret, no VPC/NAT requirement, avoids SMTP port limits,
  IAM permission scoped to verified identities. Send password reset mail **synchronously**
  before the HTTP response with a constant-time minimum response floor (e.g. pad response time
  to a fixed ~500 ms from request start) so Lambda cannot freeze mid-send and response timing
  still does not enumerate accounts.
- **Keep SMTP only:** works locally with Mailpit and against public SES SMTP endpoints on port
  587 without VPC/NAT, but keeps SMTP credentials in config and remains sensitive to outbound
  port/network policy. Still requires removing the post-response goroutine on Lambda.

## Decision

Proposed:

1. **Edge ingress: Option A (CloudFront + AWS WAF in front of Function URL)**, with the fixed WAF
   monthly cost written explicitly into `deploy/README.md` and the stack description. The
   CloudFront distribution disables caching for dynamic panel/API responses (`CachingDisabled`,
   all viewer headers/cookies/query strings forwarded as needed) and sends a per-deployment
   origin verification secret (stored in Secrets Manager and resolved by CloudFormation dynamic
   reference into the CloudFront Origin Custom Headers value at deploy time) that `behindFunctionURL`
   checks before trusting
   `requestContext` headers. Direct Function URL requests missing the secret get 403. WAF has a
   managed common rule group (excluding rules that break legitimate rich-text/JSON bodies only
   if verified in tests) and a rate-based rule on POST requests to login and form submission
   paths. Stack outputs point users at the CloudFront domain, not the raw Function URL.
2. **Secrets:** manage secret values in Secrets Manager (CloudFormation `AWS::SecretsManager::Secret`
   resources with dynamic references `{{resolve:secretsmanager:...}}` in Lambda environment, or
   runtime fetch via IAM — prefer dynamic references as the minimal change and document in
   `deploy/README.md` that anyone with `lambda:GetFunctionConfiguration` can read resolved env
   values). Non-secret settings remain plain parameters. Never pass admin password via NoEcho
   plain parameter in new installs without noting Secrets Manager alternative; existing stacks
   keep parameter names for backward compatibility during migration.
3. **OIDC:** add template parameters and `Function.Environment` entries for all `UMLAUT_OIDC_*`
   variables (`UMLAUT_OIDC_ISSUER_URL`, `UMLAUT_OIDC_CLIENT_ID`, `UMLAUT_OIDC_CLIENT_SECRET`,
   `UMLAUT_OIDC_REDIRECT_URL`, `UMLAUT_OIDC_AUTO_PROVISION`, `UMLAUT_OIDC_DEFAULT_ROLE`), with
   client secret via Secrets Manager dynamic reference. When OIDC is configured, document that
   local break-glass login remains available per ADR 0047.
4. **Public forms boundary:** keep forms in the same binary/server for now (ADR 0059 stands on
   code reuse), but explicitly **amend ADR 0051's public-plane rule**: public marketing sites stay
   100% static files on their own CloudFront domain, while form submissions intentionally POST to
   a separate hostname or dedicated path routed to the editor Lambda behind WAF (WAF rate rule
   scoped to `POST /api/v1/forms/` paths, existing body-size limit, honeypot and per-IP limit in
   DynamoDB). Forms on production stacks require `FormsOrigins` and explicit opt-in; no
   anonymous write endpoints are exposed beyond the declared forms routes. (This also amends
   ADR 0053's suggestion that forms must be a separate micro-Lambda: sharing the binary behind a
   WAF-protected edge is chosen to keep one stack until a concrete abuse case requires isolation.)
5. **Mail transport:** adopt SES v2 API over HTTPS with IAM credentials on AWS (new narrow
   interface or strategy alongside `smtpmail`, keeping `smtpmail` for local Mailpit and non-AWS
   deployments), adding `aws-sdk-go-v2/service/sesv2` (justified by eliminating SMTP credentials
   and VPC/NAT dependence). Fix `umlaut-02c` by removing `context.WithoutCancel` post-response
   goroutine delivery for password reset: send via SES API before writing the response and pad
   response latency to a fixed minimum floor to preserve non-enumeration. Form submission mail
   stays after submission persistence (ADR 0059 consequence) and must also complete (or queue
   reliably) before the Lambda handler returns.

## Consequences

- New CloudFormation resources (CloudFront distribution + OAC/origin config for function origin,
  WAF WebACL + association, Secrets Manager secrets) and `sesv2` IAM actions on the Lambda role.
- Fixed monthly WAF cost (~$5 base + rules/requests) is accepted only once owner marks this ADR
  Accepted; idle cost is no longer zero-cent but remains bounded and documented.
- `cmd/umlaut/lambda.go` middleware gains origin-secret verification tests; `deploy/README.md`
  deployment order changes (public site stack independent; admin stack outputs CloudFront URL;
  second deploy or parameter pass sets redirect/preview base URLs against CloudFront domain).
- Adding `sesv2` updates `go.mod`/`go.sum` (and is justified here per `go-idioms` policy).
- Follow-up: `umlaut-ic8.5` (blocked by ADR acceptance `umlaut-6ow`), then real-account
  verification under milestone `umlaut-ic8`.
