# Changelog

## v0.3.0

Admin panel: singleton types, revision history and restore. README rewritten for the current commands and storage. Pre-1.0: the API and the content model may still change between minor versions.

### Features

- revision history and restore from the record page (`45e6843`)
- singleton types edit their one record (`2ec8dea`)

### Documentation

- point comments to decisions that exist in this repo (`db1939d`)
- describe the current commands, storage and admin panel (`2a15e34`)

## v0.2.0

Admin panel: publish, discard, delete and duplicate from the record page. Pre-1.0: the API and the content model may still change between minor versions.

### Features

- delete, discard and duplicate from the record page (`c23e3c5`)
- publish and unpublish from the record editor (`76967c6`)

## v0.1.0

First release. Pre-1.0: the API and the content model may still change between minor versions.

### Features

- record editor with validation and scope checks (`f38ab8c`)
- select, checkbox and read-only text fields (`ca1db4b`)
- records list with filters, sort and paging (`e042394`)
- list content types and fetch one definition (`59d11fa`)
- match reference admin markup, assets and sign-in page (`d9d9f65`)
- sign-in, sign-out and session for the admin panel (`41ea7a9`)
- admin UI kit with templ components (`63901bf`)
- record labels from a field or pattern (`824978d`)
- typed block fields (`4f2ad18`)
- group fields for ordered nested entries (`13d1d5a`)
- repeatable fields with max_items (`a4df051`)
- generate slugs from a source field (`4c4a445`)
- slugs unique per type (`f744102`)
- taxonomies, flat and hierarchical (`12b2392`)
- multiple relations (`a8da705`)
- relation fields and refused deletion of referenced records (`bcdccd0`)
- singleton types with at most one record (`b543228`)
- administrators list and revoke tokens (`d52d38e`)
- reset an admin password from the command line (`2ba2771`)
- browser sessions with CSRF protection (`9d83531`)
- record who changed what, and read it (`ffa45bb`)
- HTTP endpoints for accounts (`f43bc4d`)
- HTTP endpoints for custom roles (`74b2977`)
- field rules for hidden and read-only fields (`5290e26`)
- own scope with record ownership (`f6fbb7e`)
- custom roles and per-type grants, as in the reference (`187a15b`)
- limit failed sign-ins per address and per login (`b6ef63a`)
- start with user accounts and a first administrator (`25b3be6`)
- check permissions per route with personal tokens (`b634d18`)
- add the access service (`3a22dbf`)
- hash passwords with Argon2id (`d7da483`)
- persist users and API tokens in SQLite (`b79a242`)
- add the user and token repository contract (`5d049e8`)
- keep revision history with restore and discard (`9ddaffa`)
- refuse breaking model changes at start (`70a643a`)
- filter, sort and page record lists (`115822d`)
- add select, date, datetime and slug fields (`cd82ed2`)
- update and unpublish records (`12575f6`)
- --db keeps records in a SQLite file (`f2d8332`)
- SQLite record store behind the repository interface (`134c994`)
- REST content API with admin token and serve command (`1a0d0a6`)
- service and in-memory repository for records (`079de3e`)
- load the content model and validate records (`0a19c0f`)

### Fixes

- avoid shadowing err when listing revoked tokens (`5555bd8`)
- remove in-place list filter and sort problems stably (`855c692`)
- run golangci-lint at a pinned version instead of as a go.mod tool (`f1a3113`)

### Refactoring

- split the account interface by role (`d646cda`)
- split Load and visit names in order (`c45828a`)
- one pruning rule and a split list query (`e03336a`)
- one target loader and one error mapping (`680afcb`)
- share sign-in helpers between the API and the admin panel (`14fc413`)

### Tests

- enforce layer import rules (`939a5c1`)

### Documentation

- record ui kit decision 0018 (`5f6d50f`)
- add the admin gaps the panel depends on (`58d242f`)
- admin panel architecture with layered packages (`273f27e`)
- singletons, relations and the admin UI decision (`5730568`)
- slug generation stays open; format and uniqueness are done (`8e1141d`)
- relations accept multiple references (`25d5a11`)
- sessions with CSRF are served (`8216e8e`)
- account endpoints are served (`44bd8f8`)
- correct parity statuses and add items missing from the reference (`536e474`)
- accept users, roles and permissions (`0e1a9c6`)
- describe the content model with acceptance tests (`414175a`)
- describe the editorial workflow with acceptance tests (`8a806c9`)
- align the access decision with the required behaviour (`2fd8ec9`)
- describe required access behaviour with acceptance tests (`f3ee705`)
- replace the parity list with one line per feature (`3b24517`)
- propose users, roles and permissions (`515c2e0`)
- record why bbolt and DynamoDB are not the main store (`efda650`)
- state the storage reasoning in ADR 0009 without external references (`1e94f0d`)
- decide full parity as the product scope (`10ca132`)
- replace the go-idioms skill with the engineering policy (`1663efd`)
- add feature parity inventory and phase order (`1d23f8b`)
- propose multiple storage backends behind one contract (`0e649a4`)
- propose SQLite driver and record the driver spike (`1a6520c`)
- add OpenAPI contract, tested against the served routes (`d40c575`)
- expand the Go idioms skill with common mistakes and review rules (`97ecc2d`)
- add documentation structure, ADR process and first five decisions (`87717ab`)
- add Go idioms skill for agents (`bc273a1`)

### Chores

- scope the templ context exception to the admin package (`3a8f63e`)
- add a shuffled test task (`fa55501`)
- install golangci-lint globally at a pinned version (`e49be39`)
- add golangci-lint as a pinned tool and a lint gate (`5c3a5de`)
- bootstrap umlaut with Go module, quality gates and beads (`960b80e`)
