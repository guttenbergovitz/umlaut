# Access and administration: required behaviour

This page describes what the access features must do, with the test that proves each one.
It is the input for the access decision record (ADR 0012). Items not yet decided are
marked **open**.

## 1. Authentication

- **Admin session.** A browser session uses an `HttpOnly`, `SameSite=Strict` cookie. Sessions
  are stored on the server and can be revoked. Lifetime is configurable, default 7 days.
  Every state-changing request needs a CSRF token.
  *Test:* a revoked session gets 401 on its next request; a POST without a CSRF token gets 403.
- **Personal API token.** 256 random bits, shown once, stored as a SHA-256 digest. It belongs
  to one user and carries that user's role. Revoking one token does not affect others.
  *Test:* a revoked token gets 401 at once; the plain token is absent from storage.
- **Failure responses.** Missing or invalid credentials give 401. A valid credential without
  the permission gives 403. Both use the same error shape.
  *Test:* one test per status over every protected route.

## 2. Users

- A user has a unique login, a display name, a password hash, and a status (`active` or
  `disabled`). Passwords are hashed with Argon2id; the parameters are stored with each hash.
- **First administrator.** On an empty user store, the server creates the first administrator
  from configuration. There is no default account and no public registration.
  *Test:* a fresh store with no configuration starts with no users and refuses sign-in.
- An administrator can create users, change their role, disable them, and reset another
  user's password.
- A disabled user cannot sign in, and their sessions and tokens stop working at once.
- The last active administrator cannot be disabled or demoted.
  *Test:* both operations on the last administrator are refused.
- **Operator recovery.** A command on the server sets a new administrator password. It needs
  access to the server, not to the admin UI.

## 3. Roles and permissions

- **Built-in roles:** `admin`, `editor`, `viewer`. `admin` has every permission and cannot be
  deleted or locked out.
- **Custom roles** have a slug, a name and a description. They are created and edited in the
  admin UI, without code changes. A role that still has users cannot be deleted.
- **Permission matrix.** For each role and content type, each action (`create`, `read`,
  `update`, `delete`, `publish`) has a scope: `none`, `own` (records the user created) or `all`.
- **Field rules.** For each role and content type, each field is `editable`, `read-only` or
  `hidden`.
- **Default.** A custom role with no matrix entry for a type is denied everything for that type.
  A built-in role uses its defaults, as in the reference: `editor` may create, read, update and
  publish; `viewer` may read; `admin` has everything and cannot be restricted.
  *Test:* a viewer create is refused (403); an editor delete is refused (403).
- **Reading drafts** is the read scope. A signed-in caller with read scope `all` sees the drafts
  of that type; an anonymous caller sees published records only.
  *Test:* a viewer reads a draft (200); an anonymous caller does not (404).
- **Own scope.** Each record keeps the user who created it. With scope `own`, a caller:
  creates records (which are stamped with them); lists only their own records; reads and changes
  only their own records. Reading or changing someone else's record is refused (403).
  *Test:* an author lists only their record; another author's record gives 403 on read and update.
- **Enforcement.** The rule lives in the application service, so REST, GraphQL and the admin
  UI give the same answer.
  *Test:* the same request through each surface gives the same result.
- **Ownership.** Each record stores the ID of the user who created it. `own` compares against
  that ID.
  *Test:* an editor with `own` update scope cannot change another user's record (403).
- **Hidden fields** are left out of every response that carries a record (reads, writes, publish, restore and revisions) and out of the editor form.
  *Test:* a hidden field is absent from REST responses and the form.
- **Read-only fields** appear in reads. A write that sets or changes one returns 403. An admin
  form save keeps the stored value.
  *Test:* a PUT that changes a read-only field returns 403 and leaves the value unchanged.

## 4. Declared permissions in the content model

- A content type may declare, per action, the roles allowed to perform it. An action not
  declared follows the matrix above.
- An unknown role name in the model stops the server from starting.
  *Test:* a model with an unknown role fails to load.

## 5. Sign-in extensions (separate slices)

- **Password reset by e-mail.** Only when mail delivery and a public base URL are configured.
  The request answer is the same whether or not the account exists. The link carries 32
  random bytes, is stored as a digest, expires after 30 minutes and works once. A new request
  revokes earlier unused links. Completing a reset revokes all of that account's sessions.
  *Test:* a second use of the link is refused; the answer for an unknown e-mail equals the
  answer for a known one.
- **Two-factor sign-in (TOTP).** Enrolment needs one correct code before it takes effect.
  Secrets are encrypted at rest with a key from configuration; without that key enrolment is
  refused. Recovery codes are shown once and stored as digests. Wrong codes count against the
  same rate limit as wrong passwords. Only an operator command clears a user's second factor.
  *Test:* a wrong code increments the limit counter; clearing needs the command.
- **Single sign-on (OpenID Connect), optional.** Off unless configured. Authorization Code with
  PKCE (S256), with `state` and `nonce` held server-side for 10 minutes. The ID token is
  verified for signature, issuer, audience, expiry and nonce. An identity links to a user only
  by a verified e-mail. Provisioning of new accounts is off by default and never grants
  `admin`. Local password login stays available. Provider errors go to the server log; the
  browser sees a generic message.
  *Test:* bad signature, wrong nonce, expired token, wrong audience, missing state and
  unverified e-mail are each refused.

## 6. Automated agents

- **Endpoint.** A machine interface speaks JSON-RPC 2.0 over HTTP. It accepts only a personal
  API token of a user, and it applies that user's role and rules exactly as the REST API does.
  *Test:* a call without a token gets 401; a token of a viewer cannot create a draft (403).
- **Modes.** The mode is stored in configuration or the database and set by an administrator.
  - `disabled`: the endpoint answers 404.
  - `read_only` (default): schema introspection, record lookup and search, preview, and a
    dry-run validation that writes nothing. Write tools are not listed and are refused if called.
  - `draft_write`: adds creating and updating drafts, with optional concurrency check. Agents
    never publish; publication stays a human action.
  - An environment setting fixes the mode and disables changes from the admin UI.
  *Test:* in `read_only`, `tools/list` contains no write tool and a write call is refused.
- **Dry-run validation** returns the same errors as a real write, with the path of each problem,
  and changes nothing in storage.
  *Test:* a dry run of an invalid record returns the same messages as the real write, and the
  record count is unchanged.
- **Audit.** Writes made through the endpoint are recorded with the token's user.

## 7. Audit of access changes

- Every change to users, roles, permissions, tokens and sign-in settings is recorded with
  actor, time, action and target. The record is written after the change succeeds.
  Administrators can list recent events.
  *Test:* disabling a user produces one event naming the actor and the target.
