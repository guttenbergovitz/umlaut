# Editorial workflow: required behaviour

Each rule has the test that proves it. Revisions and the basic draft/publish states exist in
umlaut already; the rest is required.

## 1. Revisions and draft state

- **Every save creates a revision** holding the record data, its author, and a creation time.
  A record points at its **published revision**. Anything newer is the draft.
  *Test:* a save after publication leaves the published revision unchanged.
- **Public reads serve the published revision.** Drafts are served only to authorised clients,
  by an explicit request flag.
  *Test:* a draft read without authorisation is refused; with the flag and rights it returns the draft.
- **Restore** copies an earlier revision into a new revision. History is never rewritten.
  *Test:* after a restore, the number of revisions grows by one.
- **Retention** is a limit per content type, default unlimited. Automatic saves are removed first.
  *Test:* beyond the limit the oldest automatic saves go; the published revision never goes.
- **Discard changes** copies the published revision back into the draft.
- **Concurrency.** An update may name the revision it was based on. If the record has moved
  on, the update is refused with 409, and the editor sees a conflict message. Reads return the
  revision as an ETag; writes may send it as `If-Match`.
  *Test:* two editors saving from the same revision: the second gets 409.

## 2. Publication status and the publish action

- **Status** is derived: `draft` (never published, or unpublished), `published` (the draft is the
  published revision), `changed` (published, with newer draft changes).
- **Publish action adapts to the status.**
  - `draft`: primary action *Publish now*; secondary *Save draft*.
  - `published`: *Save draft* is disabled until the form changes; secondary *Unpublish*.
  - `changed`: primary *Publish changes*; secondary *Save draft*, *Discard changes*, *Unpublish*.
- **Publishing from the form** saves and publishes together, validating the unsaved changes.
  Nothing typed is lost if validation fails: nothing is published and the form keeps the input.
  *Test:* a failing publish leaves the published revision and the typed input unchanged.
- **Confirmations.** *Unpublish* and *Discard changes* ask for confirmation. *Publish* does not.
- **Interface.** The panel shows "Unsaved changes" once the form changes. The browser warns
  before leaving with unsaved changes. Save and publish have keyboard shortcuts. Each
  completed action shows a notice. The panel stays visible while the form scrolls. The record
  list shows each record's status.
- **Publication dates.** The record stores when it was first published and when it was last
  published. Unpublishing keeps the first date. Both are returned as RFC 3339 timestamps.
  *Test:* unpublish, then publish again: first date unchanged, last date updated.

## 3. Scheduled publication and expiry

- A record may carry a **publish time** and an **expiry time**, in UTC. Scheduling pins the
  current saved draft. Later edits and discards do not change the pinned revision.
- **Publish now** and **Unpublish** cancel both times.
- **Changing or cancelling a schedule** checks the version shown to the editor. A stale
  version is refused.
- **Processing.** Due work is checked at start-up and then regularly (about every five seconds).
  The switch of the public pointer, the clearing of the deadline and the version change happen
  in one transaction. If both times passed during downtime, expiry is applied without first
  making the expired revision public.
  *Test:* both deadlines passed during downtime: the record ends unpublished and was never public.
- **Failures.** A scheduled publication blocked by validation or by a broken reference is
  recorded as a failure visible to the editor. It is retried only for transient storage errors.
- **Read.** A query returns the scheduled times and the pinned revision for saved records,
  including drafts.

## 4. Approval (opt-in per content type)

- A content type can declare an approval workflow. Without it, a user with publish rights
  publishes directly, as before.
- **States of the current draft:** `draft` (editable), `in_review` (frozen, awaiting a decision),
  `approved` (this exact revision is approved), `rejected` (back to draft, with a note).
- **Publishing an approval-enabled record requires `approved` for the same revision.** Nobody
  publishes an unapproved revision, including users with publish rights.
  *Test:* publish of an unapproved revision is refused.
- **Approval binds to a revision.** Any later save creates a new revision and clears the approval.
  *Test:* approve, edit, publish: refused.
- **Permissions.** Two actions added to the permission matrix: `request_review` and `approve`.
  The author of a revision cannot approve it. This is enforced in the service, not only in the UI.
  *Test:* approve by the author is refused.
- **Scheduling an approval-enabled record** is allowed only for an `approved` revision. Moving
  to a new revision removes the schedule.
  *Test:* a new save removes a pending schedule.
- Schedules are set and cleared through the API, requiring publish rights. Times are UTC.

## 5. Trash, restore and purge

- **Move to trash** unpublishes the record, cancels its schedules, removes it from search and
  records an audit event. A record that another live record references cannot be trashed.
  *Test:* a trashed record disappears from public reads, search and lists.
- **Slugs.** A trashed record does not block a new record with the same slug. Restoring a
  record whose slug is now taken fails with a clear conflict.
- **Restore** brings the record back as a draft. It is never published automatically.
- **Purge** removes the record, its revisions and its translations for good. It needs delete rights.
- **Retention.** An optional setting removes trashed records after a set number of days.
- **Views.** The admin has a Trash view with *Restore* and *Delete permanently*.

## 6. Preview for separate frontends

- **Signed preview token** names one record and optionally one locale, and expires after a
  configurable time (default 15 minutes, between 1 minute and 24 hours). It is signed with a
  secret from configuration; without one, a random per-process key is used and previews stop
  working after a restart.
  *Test:* an expired token is refused; a token with a changed signature is refused.
- **Minting** needs read rights on the record, and the owner check applies.
- **Fetching** a preview with a valid token returns the draft as a read response, with
  `Cache-Control: private, no-store`. No other credential is needed.
- **Consumer link.** A content type may declare a URL template for its frontend. The template
  fills in the token, type, id, slug and locale, each percent-encoded. A global template is the
  fallback. The editor gets a *Live preview* action when a template exists.
  *Test:* values containing spaces or `&` are encoded in the link.

## 7. Forms and submissions

- **Definition.** Forms are declared in configuration, using the same field types as content
  plus form options (placeholder, choices).
- **Validation.** Submissions are validated by the same validator as content. The server
  definition is the only authority; the client may add checks for usability.
  *Test:* the same invalid value gets the same message from a form and from a record.
- **Headless access.** The definition is readable by key. Submissions are accepted by key and
  answer with a per-field error list in the problem format.
- **Storage.** A submission is a stored record of its form, with a read/unread status. It can be
  listed, exported as CSV, and deleted. Retention is configurable.
- **Handlers.** E-mail notification with interpolated values, a webhook call with the payload,
  and a confirmation message.
- **Spam protection.** A hidden honeypot field and rate limiting on the submission endpoint. A
  captcha check can be enabled by configuration.
  *Test:* a filled honeypot is refused; the rate limit answers 429 after the set count.
- **Inbox.** The admin lists submissions, opens one, marks it read, and exports the list.
- **Not in the first version:** revisions and translations for forms, conditional questions,
  multi-step forms, custom plugins.

## 8. Navigation menus

Decided in ADR 0077.

- **Which menus exist** is configuration. **What they contain** is content, managed in the admin.
- **A menu** is one tree in one `menu` field, usually of a singleton. It has one draft and one publication.
- **An item** has a label (translatable), an optional link and items below it. A link is either a record
  reference or an address, never both. An item without a link is a heading.
  *Test:* an item with both is refused.
- **Record links** store the record's type and ID, so renaming a slug does not break a menu.
- **Deletion** of a record that a menu item links to is refused while the link exists.
- **Depth** is limited per menu (default 3), enforced when writing.
  *Test:* a fourth level is refused.
- **Read.** The API and the snapshot return the tree as stored. The site looks up linked records and
  leaves out those that are not public.
- **Admin.** A tree editor with buttons to move an item up, down, in and out. Dragging comes later.
