# 0045 Private uploads

- Status: Accepted
- Date: 2026-12-22

## Context

A form can accept a file. That file is personal data and must not appear in the public media library
(ADR 0029), where every published file has a public URL.

## Options considered

1. Store form uploads in the media library. Publishes them by accident.
2. Store them in the media folder under a hidden name. Still reachable by anyone who guesses the URL.
3. A private storage area, separate from media, with no public URL, served only through an authorised
   endpoint bound to the submission.

## Decision

Option 3.

- Form uploads go to a private area of the storage, separate from the media namespace.
- No public URL exists for them. The application streams a file only to a user authorised to read its
  submission.
- Their lifecycle follows the submission. Retention deletion removes the files.
- Uploads never appear in the media library.
- A submission file value holds a private path, not a media record ID, so the form cannot reference the
  library by mistake.

## Consequences

- The storage layer must support a private area that the web server never serves. Object-storage backends
  need a matching policy in the deployment notes.
- Deleting a submission deletes its files; the operator is told this in the retention settings.
