# Content model: required behaviour

Each rule has the test that proves it. Items marked done already exist in umlaut with tests.

## 1. Declaration

- **One file declares the model.** Types are declared in YAML, read at start-up, and validated
  before the server accepts traffic. Invalid declarations stop the start with the exact location.
  *Test:* an unknown key or a wrong type in the file stops the start and names the line.
- **Three kinds of type.** Collections (many records), singletons (exactly one record), and
  taxonomies (terms, optionally hierarchical). All three share fields, validation, revisions,
  localisation, relations and storage. Only the behaviour differs.
  *Test:* the same field rule is enforced identically for all three kinds.
- **No schema editing in the admin.** The model changes only through the file.
- **Schema hash.** The server stores the normalised model. Comments, formatting and key order
  do not change the hash.
  *Test:* reordering keys in the file does not change the stored hash.

## 2. Schema changes against stored data

- **Classification.** A change is `safe` (added type, added optional field, admin-only change),
  `checked` (changed field or type, added required field without default), or `removed`
  (removed field or type).
- **Validation of stored data.** Every current draft and published record is validated against
  the new model before the change is accepted.
  - All values fit: the change is recorded and a report is printed.
  - Only removed fields or removed types have values: start needs explicit acknowledgement.
    Those values stay in storage, become read-only, and are dropped on the next editor save.
  - Any other invalid value refuses the start, with or without acknowledgement.
  *Test:* each of the three outcomes, with a fixture for each.
- **Plan command.** Prints the same report without writing. Exit code 0 when start proceeds,
  2 when acknowledgement is needed, 1 when refused.
  *Test:* the plan command leaves the stored model and the data unchanged.
- **Migration files** for renames, conversions and locale toggles are a separate, later item.

## 3. Fields

- **Text.** Required, optional maximum length (counted in characters), optional default.
- **Textarea.** As text, shown as a multi-line control.
- **Number and integer.** Range limits optional; stored as numbers.
- **Boolean.** True or false; a missing value uses the default, else false.
- **Select (single).** Ordered options, each with a stored key and an editor label. At least one
  option; keys not empty; default must be a declared key. Unknown keys are refused.
- **Select (multiple).** Ordered array of declared keys, optional limit from 1 to 100 (default 100).
  Duplicates and unknown keys are refused. A required multiple select needs at least one key.
  An explicit empty array clears an optional field, even if it has a default.
  *Test:* a duplicate key, an unknown key, and one key over the limit are each refused.
- **Date.** Calendar date `YYYY-MM-DD`, validated as a real date.
- **Datetime.** RFC 3339 with `Z` (UTC only). Offsets other than `Z` are refused.
- **Slug.** Lowercase letters, digits and single hyphens, optional maximum length.
  *Test:* `Hello World`, `a--b` and `-a` are refused.
- **Email.** One address, ASCII dot-atom local part, DNS-style domain; internationalised domains
  allowed. Original spelling is stored.
- **URL.** Absolute HTTP or HTTPS with a host. Whitespace, control characters, backslashes and
  malformed percent escapes are refused. Syntax check only.
  *Test:* `javascript:` and `http://` without host are refused.
- **Defaults.** Omitted fields take their declared default, including inside nested items.
  An explicit JSON `null` is allowed for optional fields; an empty JSON string is invalid.
  A blank admin input means omitted.
- **Collection (repeatable).** An ordered list of objects, each validated against the declared
  fields. Order is kept through reads and writes. Optional limit from 1 to 100 (default 100).
  Nested collections are refused; nesting depth is at most four.
  *Test:* a list order survives a write and a read; item 101 is refused.
- **Block (typed).** An ordered list where each item has a declared type and its own fields.
  *Test:* an item with an unknown block type is refused, with an indexed path such as `blocks[1].type`.
- **Validation errors** name the indexed path, for example `sections[1].heading`. All errors in a
  write are returned together, not only the first.
  *Test:* two invalid fields produce two errors with their paths.

## 4. Relations

- **Declared targets.** A relation names a target type. The target must exist in the model,
  including the source type itself.
  *Test:* an undeclared target stops the start.
- **Existence and type checked on write**, in the same transaction as the write. A deleted or
  wrong-typed target is refused.
- **Filtered choices.** A relation may declare equality conditions on target fields, combined
  with AND. Checked on save, publication, scheduled publication and restore. A published record
  keeps its reference if its target later stops matching the filter; the editor may replace it
  on the next save.
  *Test:* a target that fails the filter is refused on save; the same target stays visible on
  a published record.
- **Deletion protection.** A record referenced by another record's current draft or published
  snapshot cannot be deleted. The refusal names the first blocking record and field.
  *Test:* deleting a referenced record returns a refusal naming it.
- **Labels.** Each type may declare a label: a field name or a pattern with `{field}`
  placeholders. Without it, the title, then the name, then the ID is used.
  *Test:* a label pattern with an unknown field is refused at start.
- **Pickers.** The editor searches up to 50 records by label, case-insensitive, and also accepts a
  record ID directly. Labels of current references load with the editor.
- **Singletons** exist at most once across all locales. Creating a second one is refused, also
  under concurrent requests.
  *Test:* two concurrent creates produce one record and one refusal.

## 5. Placement and derived values

- **Admin placement.** A field may sit in the main area or the sidebar, and in a named tab.
  Placement never changes validation or storage.
- **Fallback.** A scalar field may declare a fallback: another field, a pattern, the publication
  date or the label. A blank value is not stored; reads return the derived value and say which
  fields were derived. Filtering and sorting use the fallback.
  *Test:* a blank field returns the fallback in reads, and sorting uses it.
- **Slug.** A slug is not changed silently by a fallback; it keeps its write-time rules.

## 6. Slugs and public lookup

- **Uniqueness** of a top-level slug per type and locale, across current drafts and published
  records of all other records. A conflict is a field validation error.
  *Test:* two records with the same slug in the same locale: the second is refused.
- **Same slug in different locales** is allowed.
- **Storage enforces it** as well as the application check, so a race cannot produce two records
  with the same slug. A lost race returns the same validation error.
  *Test:* two concurrent writes with the same slug: one succeeds, one gets the validation error.
- **Public lookup** by type, slug and locale returns published records only. Drafts never resolve.
  The old slug keeps resolving until the new one is published; then the old slug is not found.
  *Test:* the draft's new slug is not found publicly until publication.
- **ID lookup** is unchanged and stable.
- **No redirect history** is stored. Redirects belong to the consumer.

## 7. Items not in this section

- Localised values and locale fallback: section 3 of the feature list.
- Rich text: section 2.
- Media and file fields: section 4.
- Schema migration files: a separate item in the list.
