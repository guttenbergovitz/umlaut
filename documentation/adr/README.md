# Architecture Decision Records

ADRs explain decisions that affect the structure of the system or impose lasting
costs: language, dependencies, storage, API and schema contracts, operations.
Routine implementation choices do not need one.

## Process

1. Search existing ADRs for the same decision.
2. Copy `0000-template.md` to the next four-digit number and a short kebab-case
   title. Add the record to the table below.
3. Record the context, the options, the decision and its consequences.
4. Mark a new proposal `Proposed` and discuss it before implementation. When it
   is accepted, change the status to `Accepted` and implement against it.
5. Never erase a decision. When one changes, mark the old record
   `Superseded by NNNN` and write a new one.

## Records

| Number | Title | Status |
| --- | --- | --- |
| 0001 | Go as the implementation language | Accepted |
| 0002 | Contract-first: schemas and API contracts before code | Accepted |
| 0003 | Test-first development with behaviour-named tests | Accepted |
| 0004 | Content types defined in YAML | Accepted |
| 0005 | In-memory repository behind an interface for the proof of concept | Accepted |
| 0006 | A single admin token for the proof of concept | Accepted |
| 0007 | SQLite driver for the durable store | Accepted |
| 0008 | Multiple storage backends behind one repository contract | Proposed |
| 0009 | Product scope is full parity with the reference CMS | Superseded in part by 0051 |
| 0012 | Users, roles and permissions | Accepted |
| 0013 | Browser sessions and CSRF protection | Proposed |
| 0014 | Singleton types | Accepted |
| 0015 | Relations, references and taxonomies | Accepted |
| 0016 | Admin UI in umlaut with templ | Proposed |
| 0017 | Admin panel architecture | Accepted |
| 0018 | UI kit matches the reference markup and assets | Accepted |
| 0019 | Admin routes for content types | Accepted |
| 0021 | API standards: OpenAPI 3.1, HTTP semantics and JSON Schema | Accepted |
| 0022 | API versioning and deprecation | Accepted |
| 0023 | Problem details for API errors | Accepted |
| 0024 | Filtered relation choices | Accepted |
| 0025 | Inline editing of related records | Accepted |
| 0026 | Image delivery with gorklet | Accepted |
| 0027 | Media derivative URLs and presets | Accepted |
| 0028 | Non-destructive crop box | Accepted |
| 0029 | Media library and editor preview | Accepted |
| 0030 | Rich text field | Accepted |
| 0031 | Images, tables and embeds in rich text | Accepted |
| 0032 | Localisation model and storage | Accepted |
| 0033 | Localisation policy per content type | Accepted |
| 0034 | GraphQL alongside REST | Superseded in part by 0051 |
| 0035 | Webhooks and delivery history | Accepted |
| 0036 | Full-text search | Superseded in part by 0051 |
| 0037 | Content export and projections | Accepted |
| 0038 | Slug uniqueness and lookup | Accepted |
| 0039 | Slug claims enforced by storage | Accepted |
| 0040 | Explicit publish, partial updates and field visibility | Accepted |
| 0041 | List paging reports has_next | Accepted |
| 0042 | Repeatable collection field | Accepted |
| 0043 | Typed block field | Accepted |
| 0044 | Forms and submissions | Accepted |
| 0045 | Private uploads | Accepted |
| 0046 | Scheduled publication and expiry | Accepted |
| 0047 | OpenID Connect single sign-on | Accepted |
| 0048 | Password reset and TOTP sign-in | Accepted |
| 0049 | API standards alignment | Accepted |
| 0050 | Published snapshot | Accepted |
| 0051 | AWS-first serverless positioning | Accepted |
| 0052 | Declared access patterns and list limits | Accepted |
| 0053 | Scope trim under AWS-first positioning and no embedded bbolt cache | Accepted |
| 0054 | Shared state across instances | Accepted |
| 0055 | Editorial surface before AWS wiring | Accepted |
| 0056 | Writing and publishing translations | Accepted |
| 0057 | Upload and insert media from the editor | Accepted |
| 0058 | Preview in the consumer site | Accepted |
| 0059 | Forms: how the first slice is built | Accepted |
| 0060 | Images, files and relations inside blocks and groups | Accepted |
| 0061 | Single groups and editor tabs | Accepted |
| 0062 | Tables and embeds are back in scope | Accepted |
| 0063 | Finding records by title in the panel | Accepted |
| 0064 | A record carries its last change time | Accepted |
| 0065 | A video field | Accepted |
| 0066 | Named sections in the editor | Accepted |
| 0067 | Approval before publication | Accepted |
| 0068 | Sidebar icons per collection | Accepted |
