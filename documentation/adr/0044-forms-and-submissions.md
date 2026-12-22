# 0044 Forms and submissions

- Status: Accepted
- Date: 2026-12-22

## Context

Sites collect input: contact forms, sign-ups, feedback. Each needs the same validation as content, a
place to store submissions, and a way to read them. Building forms outside the content model would make
validation diverge.

## Options considered

1. Forms as a third-party service. Data leaves the site, and validation lives in two places.
2. Forms as content records. Submissions mixed with articles; editors see them in the same lists.
3. Forms defined in YAML beside the content model, validated by the same validator, with submissions in
   their own store.

## Decision

Option 3.

- A `forms:` section (its own file) declares fields from the same field types as the content model, plus
  form options such as placeholder and choices.
- Server-side validation uses the content validator. The server definition is the only validation
  authority; a client may add checks for its own user experience.
- `GET /api/v1/forms/{key}` returns the definition. `POST /api/v1/forms/{key}/submissions` accepts a
  submission, validates it and answers with problem details per field (ADR 0023).
- Submissions are stored per form, can be listed, exported as CSV and marked read or unread.
- Retention and deletion of submissions are configurable, because submissions hold personal data.
- Handlers in the first version: an e-mail notification, a webhook (ADR 0035) and a confirmation message.
- Spam protection: a honeypot field and rate limiting on the submission endpoint. A captcha check can be
  configured later.
- Forms do not take part in revisions or localisation in the first version.

## Consequences

- One validator for content and forms, so a rule written once applies to both.
- Submissions are personal data: retention and export need an operator decision, and their handling is
  part of the deployment notes.
- Form files and uploads follow ADR 0045.
