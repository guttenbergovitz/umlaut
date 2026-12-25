# 0059 Forms: how the first slice is built

- Status: Accepted
- Date: 2026-12-25

## Context

ADR 0044 decides what forms are: defined in YAML, validated by the content validator, stored apart
from content, with e-mail, webhook and confirmation handlers. ADR 0053 then made them conditional on a
further ADR, suggesting a separate Lambda. Landing pages always have forms, so the requirement that
was awaited exists. ADR 0044 leaves open where forms run, who reads submissions and how mail is sent.

## Options considered

1. **A separate Lambda with its own API Gateway.** Isolates public writes, but nothing runs locally as
   one program, and nothing AWS has been deployed yet.
2. **In the umlaut server, behind its own package.** Works wherever umlaut runs, and can be split into a
   Lambda later because it shares only the validator and the store interface.
3. **An external form service.** Personal data leaves the installation; rejected in ADR 0044.

## Decision

Option 2.

- Forms are read from their own file, `--forms` or `UMLAUT_FORMS_PATH`. A form key may not equal a
  collection name.
- The public endpoints are those of ADR 0044. Submission is limited by body size, by the existing rate
  limiter per client address and by a honeypot field. Browsers may call it only from
  `UMLAUT_FORMS_ORIGINS`.
- Submissions have their own store, listed by form and time without a scan (ADR 0052). SQLite and memory
  come first, DynamoDB follows.
- Reading, marking and deleting submissions uses role grants on the form key. Export escapes values that a
  spreadsheet would run as a formula.
- Mail goes through SMTP, which also serves Amazon SES. Recipients come from the form definition only,
  never from the submission. The confirmation is shown on screen; no mail is sent to the address a visitor
  typed, so the form cannot be used to send mail to strangers.
- A form declares `retention_days`; older submissions are removed.
- File fields (ADR 0045) and webhooks (ADR 0035) come after the above.

## Consequences

- A submission is stored before mail is tried, so a mail failure loses nothing.
- The server now accepts anonymous writes. A public installation needs the limits above turned on by default.
- Outbound mail also unblocks password reset by e-mail.
