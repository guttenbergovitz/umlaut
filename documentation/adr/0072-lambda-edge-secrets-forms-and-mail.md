# ADR 0072: Lambda edge protection, secrets, public forms and mail transport

- **Status:** Accepted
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


## Implementation scope note (2026-12-29)

Accepted by the human owner on 2026-12-28 (`umlaut-6ow` closed). Implementation beads `umlaut-ic8.5` and
`umlaut-02c` (fixed here by removing the post-response reset goroutine). Branch `feat/lambda-edge-ses`
(stacked on `feat/schema-cli-gate`). Concrete choices fixed before code:

- **Edge ingress topology in `deploy/lambda.yaml` (Option A):**
  - `AWS::CloudFront::Distribution` (`EditorDistribution`) in front of the Lambda Function URL:
    - Origin `DomainName` = Function URL hostname (`!Select [2, !Split ["/", !GetAtt Url.FunctionUrl]]`),
      `HttpsOnly` (`OriginProtocolPolicy: https-only`), HTTPS origin port 443.
    - `DefaultCacheBehavior` uses managed **CachingDisabled** cache policy (`CachePolicyId:
      4135ea2d-6df8-44a3-9df3-4b5a84be39ad` — dynamic panel/API responses are never cached at the edge),
      `ViewerProtocolPolicy: redirect-to-https`, all HTTP methods allowed (`CachedMethods` GET/HEAD only),
      and AWS managed **AllViewerExceptHostHeader** origin request policy
      (`b689b0a8-53d0-40ab-baf2-68738e2966ac`; corrected on 2026-12-29 from AllViewer, because a Function URL
      expects its own domain in `Host`) so
      cookies, auth headers and query strings reach the server (needed for admin session cookies, API
      bearer tokens and OAuth callbacks).
    - Origin Custom Header `X-Umlaut-Origin-Secret` set to Secrets Manager dynamic reference
      `{{resolve:secretsmanager:${OriginVerifySecret.Arn}:SecretString:token}}`.
    - `DistributionConfig.WebACLId` attaches the stack's `AWS::WAFv2::WebACL` directly to the distribution
      (`Scope: CLOUDFRONT`, `DefaultAction: Allow`, `VisibilityConfig` on ACL and rules, rules:
      `AWSManagedRulesCommonRuleSet` with `OverrideAction: None` and a rate-based rule with
      `AggregateKeyType: IP` (limit 100 per 5-minute window) scoped down to `POST` requests to
      `/admin/login`, `/api/v1/auth/token` and `/api/v1/forms/` via `AndStatement` method EXACTLY POST +
      `OrStatement` URI STARTS_WITH conditions; `Action: Block` on the rate rule). No managed common rules
      are excluded without real AWS verification (none excluded here).
    - `deploy/README.md` documents explicitly that AWS WAF with `Scope: CLOUDFRONT` is a global resource
      that CloudFormation provisions in `us-east-1` (the stack/WAF must be deployed where CloudFront WAF
      resources are allowed — region `us-east-1` for the admin stack's WAFv2 CLOUDFRONT scope, or WAF
      association moved to the `us-east-1` edge account stack), and the fixed WAF monthly cost (~$5 WebACL
      base fee plus per-rule and per-request charges) is now accepted by the owner with ADR 0072 — idle
      cost is no longer zero-cent, bounded and stated in stack `Description` and `deploy/README.md`.
  - Stack `Outputs`: `AdminUrl` now points to `https://${EditorDistribution.DomainName}/admin/` (the
    CloudFront domain), plus `EditorCloudFrontDomain` (`!GetAtt EditorDistribution.DomainName`); the raw
    Function URL remains available as `LambdaFunctionUrl` output for reference. `deploy/README.md`
    documents that after the first deploy you pass `PublicBaseUrl` / `PreviewUrl` for the new stack and
    set `UMLAUT_PUBLIC_BASE_URL` accordingly (or redeploy with `PublicBaseUrl=https://<domain>`).
- **Origin secret verification in Go middleware (`cmd/umlaut/lambda.go`):**
  - New `behindFunctionURLWithSecret(secret string, next http.Handler) http.Handler`; existing
    `behindFunctionURL(next)` calls it with `""` (keeps all existing `lambda_test.go` cases unchanged).
  - When `secret` is non-empty, middleware first checks `X-Umlaut-Origin-Secret` with
    `crypto/subtle.ConstantTimeCompare` — missing or wrong value gets `403` before touching request context
    headers or running any handler. On success it deletes `X-Umlaut-Origin-Secret` from `r.Header` (so the
    secret never propagates into app handlers/logs) and then applies the existing `X-Amzn-Request-Context`
    client IP and HTTPS restoration. When `UMLAUT_ORIGIN_SECRET` is empty it behaves as before.
  - Correction 2026-12-29: behind CloudFront the request context address is the CloudFront server, so with
    a valid secret the client IP is the last `X-Forwarded-For` entry that is not that server.
  - `serve.go` passes `getenv("UMLAUT_ORIGIN_SECRET")` to it on Lambda. `lambda.yaml` sets
    `UMLAUT_ORIGIN_SECRET` on `Function` via the same Secrets Manager dynamic reference to the generated
    `OriginVerifySecret` (`AWS::SecretsManager::Secret` with `GenerateSecretString` key `token`,
    `PasswordLength: 48`, `ExcludePunctuation: true`).
- **Secrets in Secrets Manager and OIDC env:**
  - New `OriginVerifySecret` is generated by CloudFormation in Secrets Manager. For the existing secret
    settings (`AdminPassword`, `AdminToken`, `SmtpUrl`, `TotpKey`, `PreviewSecret`, plus new optional
    `OidcClientSecret`), existing NoEcho stack parameter names remain for backward compatibility during
    migration (each gains `Default: ""` where not already present); CloudFormation `Conditions`
    (`HasAdminPassword`, etc., true when the parameter string is non-empty) create `AWS::SecretsManager::Secret`
    resources (`SecretString: !Ref <param>`) only for non-empty values (Secrets Manager rejects empty
    `SecretString`), and `Function.Environment.Variables` use `Fn::If` selecting a `!Sub` Secrets Manager
    dynamic reference (`{{resolve:secretsmanager:${...Secret.Arn}:SecretString}}`) when non-empty, or `""`
    otherwise. Non-secret settings stay plain parameters. `deploy/README.md` documents that anyone with
    `lambda:GetFunctionConfiguration` can read resolved environment values and shows passing existing
    external Secrets Manager ARNs via further env entries if desired.
  - OIDC template parameters: `OidcIssuerUrl` (`""`), `OidcClientId` (`""`), `OidcClientSecret` (NoEcho, `""`),
    `OidcRedirectUrl` (`""`), `OidcAutoProvision` (`"false"`), `OidcDefaultRole` (`""`). `Function.Environment`
    gets all six `UMLAUT_OIDC_ISSUER_URL`, `UMLAUT_OIDC_CLIENT_ID`, `UMLAUT_OIDC_CLIENT_SECRET`,
    `UMLAUT_OIDC_REDIRECT_URL`, `UMLAUT_OIDC_AUTO_PROVISION`, `UMLAUT_OIDC_DEFAULT_ROLE` entries (client
    secret via `Fn::If` + dynamic reference). `deploy/README.md` documents OIDC setup and local break-glass
    login per ADR 0047.
- **Public forms boundary:**
  - Code sharing (one binary/server) stands per ADR 0059. As ADR 0072 states, it amends ADR 0051's public-plane
    rule and ADR 0053's separate micro-Lambda suggestion only for form POSTs: marketing pages stay 100%
    static on their own CloudFront, while form submissions intentionally POST to the WAF-protected admin
    edge path `/api/v1/forms/...`. Both ADR 0051 and ADR 0053 stay `Accepted` (ADR 0072 references them as
    amended in part; their headers are not given non-standard statuses so `docsgen` indexes stay clean).
    The amendment is recorded in `deploy/README.md`, `documentation/architecture/overview.md` and `AGENTS.md`.
  - In `deploy/lambda.yaml`: parameter `EnablePublicForms` (`AllowedValues: ["true", "false"]`, `Default:
    "false"`) passed as env `UMLAUT_PUBLIC_FORMS_ENABLED` on `Function`; `FormsOrigins` remains an explicit
    parameter. In `serve.go` when `AWS_LAMBDA_FUNCTION_NAME` is set (production Lambda), the public
    `/api/v1/forms/` routes are mounted **only** when `UMLAUT_PUBLIC_FORMS_ENABLED == "true"` **and**
    `UMLAUT_FORMS_ORIGINS` is non-empty; otherwise they are not mounted (requests fall through to the API
    router and get 404, so no anonymous form write endpoint exists by default on the stack) and `slog.Warn`
    explains at start-up why public forms are off. Local non-Lambda `serve` behaviour is unchanged (existing
    local forms tests pass unchanged). Public form POSTs on the edge are covered by the WAF rate-based rule
    above, plus existing body-size limit (`maxBodyBytes`), honeypot and DynamoDB per-IP limit (ADR 0059).
- **Mail transport — SES v2 over HTTPS and synchronous password reset (`umlaut-02c`):**
  - Add `github.com/aws/aws-sdk-go-v2/service/sesv2` (new service module justified by ADR 0072 to remove SMTP
    password secrets, VPC/NAT Gateway fixed hourly cost and SMTP port limits). New small package
    `internal/sesmail` with `Mailer` (`Send(ctx context.Context, to []string, subject, body string) error`
    matching `admin.Mailer` and `forms` mail interface) built on a narrow `SESAPI` interface (`SendEmail` —
    tested with a mock client recording `*sesv2.SendEmailInput`, no AWS account needed) sending plain-text
    `Simple` email with `UTF-8` Subject/Text from the configured sender.
  - Shared sender address setting is `UMLAUT_SMTP_FROM` (one canonical sender env name for both SMTP and
    SES; documented). `serve.go` `newMailer` returns a narrow `mailSender` interface (`Send(...)`); when
    `UMLAUT_SES_REGION` is set it builds `sesmail.New(cfg, from)` for that region (refusing start if
    `UMLAUT_SMTP_FROM` is empty); otherwise it uses `smtpmail` when `UMLAUT_SMTP_URL` is set (local Mailpit
    and non-AWS deployments unchanged). `lambda.yaml` adds parameter `SesRegion` (`Default: ""`) and env
    `UMLAUT_SES_REGION` on `Function`, plus IAM `ses:SendEmail` and `ses:SendRawEmail` on
    `arn:${AWS::Partition}:ses:${AWS::Region}:${AWS::AccountId}:identity/*` on `Role` (scoped to identities
    in the account/region, never `*`). `checkFormMail` checks against the shared `mailSender` interface.
  - `forms.Options.Mail` and `forms.notify` change from concrete `*smtpmail.Mailer` to interface
    `MailSender` (`Send(ctx, to, subject, body) error`) — compatible with existing `*smtpmail.Mailer`
    assignments in tests. Form mail still runs **after** submission persistence and **before** writing the
    response (already synchronous), with a bounded 15-second timeout instead of unbounded `WithoutCancel`.
  - Fix `umlaut-02c` in `internal/admin/reset.go`: remove `go h.sendResetLinks(context.WithoutCancel(...))`
    goroutine and the stale `ponytail` comment. Run `sendResetLinks` **synchronously before writing the
    response** (with bounded context timeout of 8 s so it cannot eat the whole 30 s Lambda timeout), then
    pad the response to a minimum latency floor `h.resetFloor` (default `500ms`, configurable via
    `WithResetFloor` Option for tests; values <= 0 use the default) with a timer so both known and unknown
    accounts return the exact same body and comparable timing, and Lambda never freezes with an unsent
    reset e-mail. Failing e-mail sends are logged as before without changing the non-enumerating 200
    response. Tests prove with channels (no sleep-based assertions) that `ServeHTTP` does not return before
    `mailer.Send` completes and that the response floor holds.
- **No REST API contract change:** no new/changed REST routes in `contracts/openapi.yaml` for this wave
  (public forms opt-in changes whether `/api/v1/forms/...` is mounted on Lambda, not its request/response
  shape). Contract commit marks ADR 0072 `Accepted` and pins env/stack parameter names and origin header
  name in this scope note. Tests read `lambda.yaml` structure (parameters, env dynamic references/If
  branches, CloudFront origin custom header + `WebACLId` + `CachingDisabled` policy ID, WAF rules and
  `VisibilityConfig`, IAM SES and no table-management actions, `Outputs.AdminUrl` pointing to CloudFront)
  and verify Go unit behaviour for middleware, SES mailer, reset sync/floor and Lambda forms gating.
