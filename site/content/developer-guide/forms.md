---
title: "Forms"
description: "Declare a form, post submissions from your site, and where they are kept."
weight: 25
---

Forms are declared in their own file and served when umlaut starts with `--forms forms.yaml`
(or `UMLAUT_FORMS_PATH`). See ADR 0044 and 0059.

```yaml
forms:
  contact:
    message: Thank you. We will answer soon.
    retention_days: 90      # required: submissions are personal data
    fields:
      name: {type: text, required: true, max_length: 200}
      email: {type: email, required: true}
      body: {type: textarea, required: true, max_length: 5000}
      consent: {type: boolean, required: true}   # a required boolean must be true
    notify: [office@example.org]                 # optional
```

Field types: `text`, `textarea`, `number`, `integer`, `email`, `url`, `boolean`, `date`, `datetime`, `select`.

## Posting from your site

Set `UMLAUT_FORMS_ORIGINS` to the addresses of your sites, comma-separated, such as `https://example.org`.

```js
const response = await fetch("https://cms.example.org/api/v1/forms/contact/submissions", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ name, email, body, consent: true, _hp: trap.value }),
});
```

- `_hp` is a honeypot: render it as a hidden input and send its value. When a program fills it, the
  submission is answered as received and thrown away.
- A `201` answer carries `message` to show. A `400` lists each invalid field in `errors`.
- One address may send 10 submissions in 15 minutes, then gets `429`. A body may be up to 64 KiB.
- `GET /api/v1/forms/{key}` returns the definition, to render the form from.
- Behind a proxy, set `UMLAUT_TRUSTED_PROXIES`, or every visitor counts as one address.

## Where submissions go

They are kept in the SQLite database, or in the identity table on DynamoDB, apart from content, and removed after `retention_days` when the next
one arrives or the inbox is opened. Without `--db` they last until the process ends.

The panel lists each form under **Forms**: open a submission, mark it read, delete it, or **Export CSV**.
Administrators always see it. Any other role needs a grant on the form (**Roles**, then the form's name):
the built-in right to read content does not reach submissions.

## E-mail

A form with `notify` mails each submission to those addresses. Set the server and the sender:

```bash
UMLAUT_SMTP_URL=smtp://user:password@smtp.example.org:587   # smtps:// for TLS from the start (465)
UMLAUT_SMTP_FROM=cms@example.org
```

- umlaut does not start if a form has `notify` and neither `UMLAUT_SMTP_URL` nor `UMLAUT_SES_REGION` (with `UMLAUT_SMTP_FROM`) is configured. With `UMLAUT_SES_REGION` set, mail is sent through Amazon SES v2 HTTPS API using IAM credentials (no SMTP password needed); without it SMTP via `UMLAUT_SMTP_URL` is used.
- **On AWS Lambda** public `/api/v1/forms/` endpoints are mounted only when the stack enables them explicitly (`EnablePublicForms=true` and non-empty `FormsOrigins` — ADR 0072). Without that opt-in they are not exposed at all on Lambda. Local `serve` is unchanged.
- Special characters in the user or password are percent-encoded. Amazon SES works with its SMTP
  credentials.
- TLS is required unless the server is on the same machine.
- The submission is stored first. A delivery that fails is logged and not retried; the inbox still has it.
- The message carries the submitted values, and `retention_days` does not reach the copy in a mailbox.
- Only the addresses in `notify` receive mail. Nothing is sent to an address a visitor typed.
