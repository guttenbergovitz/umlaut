# ADR 0082: Webhook on a form submission

- **Status:** Accepted
- **Date:** 2026-12-29

## Context

ADR 0044 lists a webhook among the handlers of a form, and ADR 0059 puts it after storage and mail, which are built
(`umlaut-8xo.4`). Today a submission reaches people through the panel's inbox, a CSV export and an e-mail. No other
program can receive one: the API takes submissions but has no route to read them.

ADR 0074 has everything needed to deliver: a file with named receivers and secrets, signed requests, retries, a queue
on AWS and a delivery history. It was made for changes of public content, and its message carries no data, because a
receiver can read the public record itself. A submission is different in two ways:

- It is personal data, and it leaves the installation when it is sent.
- A receiver that gets only an ID has no way to read the rest.

A receiver configured today without an `events` filter gets every event. It must not start to receive submissions.

## Options considered

### Option A: only a signal

The message says that form `contact` got submission `x` at a given time.

- Benefits: no personal data leaves.
- Costs and risks: enough to notify a person, who then opens the panel. Useless for a CRM or a newsletter list.

### Option B: a signal, and the fields that the form names

As A, and a form may list the fields to send with it.

- Benefits: serves both uses. What leaves is written in one place, beside the form's `retention_days`, and is reviewed
  with it.
- Costs and risks: on AWS the listed values wait in the queue, and in its dead-letter queue for up to 14 days.

### Option C: a signal, and an API route to read submissions

- Benefits: the receiver reads with its own account, and a role decides what it may see.
- Costs and risks: a new route that exposes personal data, an account and a token for each receiver, and a receiver
  that must call back. Most services that accept a webhook cannot do that.

## Decision

Option B.

**Forms file.** A form names one receiver, and the fields it gets:

```yaml
forms:
  contact:
    retention_days: 90
    webhook:
      to: crm                      # a name from the webhooks file
      fields: [name, email, topic] # left out: only the signal
```

**Webhooks file.** There is a new event, `form.submitted`. A receiver gets it only when its `events` name it. Without
`events` it gets the three content events, as before. The server does not start when a form names a receiver that does
not exist or does not list the event, or a field that the form does not have.

**Message.**

```json
{"event": "form.submitted", "form": "contact", "id": "…", "at": "2026-12-29T18:00:00Z",
 "data": {"name": "Ana", "email": "ana@example.org", "topic": "sales"}}
```

`data` is absent when no fields are listed. The signature, the headers, the retries and the queue are those of ADR 0074.
`X-Umlaut-Delivery` is the same for every attempt, so a receiver can drop a repeated one.

**Order.** The submission is stored first. A failed delivery never loses it and never changes the visitor's answer. The
request waits only until the message is in the queue.

**History.** The page of recent deliveries shows the receiver, the event and the result. It never shows the form's data.

## Consequences

- The person who runs the site answers for the receiver: deleting a submission in umlaut, by hand or by
  `retention_days`, does not delete the copy that was sent. The forms guide says so.
- Chat services such as Slack or Teams expect their own message format. They need a small relay or an automation
  service in between, as they do for content webhooks.
- Spam that passes the honeypot is sent too. The limit per address applies before it.
- A form without `webhook` and a receiver without `form.submitted` work as they do now.

## Not included

- Files sent through a form (ADR 0045), which are not built.
- A message format for a named service, and field names mapped to those of a CRM.
- More than one receiver for a form.
- An API route to read submissions.
