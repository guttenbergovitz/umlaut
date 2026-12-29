# Agent Instructions

This project uses **bd** (beads) for issue tracking. Run `bd prime` for full workflow context.

> **Architecture in one line:** Issues live in a local Dolt database
> (`.beads/dolt/`); cross-machine sync uses `bd dolt push/pull` (a
> git-compatible protocol), stored under `refs/dolt/data` on your git
> remote — separate from `refs/heads/*` where your code lives.
> `.beads/issues.jsonl` is a passive export, not the wire protocol.
>
> See [sync-concepts](https://github.com/gastownhall/beads/blob/main/docs/core-concepts/sync-concepts.md)
> for the one-screen overview and anti-patterns (don't treat JSONL as the
> source of truth; don't `bd import` during normal operation; don't
> reach for third-party Dolt hosting before trying the default).

## Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work atomically
bd close <id>         # Complete work
bd dolt push          # Push beads data to remote
```

## Non-Interactive Shell Commands

**ALWAYS use non-interactive flags** with file operations to avoid hanging on confirmation prompts.

Shell commands like `cp`, `mv`, and `rm` may be aliased to include `-i` (interactive) mode on some systems, causing the agent to hang indefinitely waiting for y/n input.

**Use these forms instead:**
```bash
# Force overwrite without prompting
cp -f source dest           # NOT: cp source dest
mv -f source dest           # NOT: mv source dest
rm -f file                  # NOT: rm file

# For recursive operations
rm -rf directory            # NOT: rm -r directory
cp -rf source dest          # NOT: cp -r source dest
```

**Other commands that may prompt:**
- `scp` - use `-o BatchMode=yes` for non-interactive
- `ssh` - use `-o BatchMode=yes` to fail instead of prompting
- `apt-get` - use `-y` flag
- `brew` - use `HOMEBREW_NO_AUTO_UPDATE=1` env var

## Direction

What to build next, in which order and how to check it: `documentation/product/roadmap.md`. Read it before
picking a task, and inspect `bd show <id>` (notes and dependencies) plus `CHANGELOG.md` before trusting a
bead's prose — several older beads describe already-shipped features.

Scope context every agent needs:

- Direction is **AWS-first serverless with a static public plane** (ADR 0051, ADR 0052, ADR 0053). Public
  visitors are meant to hit only static files on S3 + CloudFront — never CMS code or DynamoDB. Full parity
  with the reference CMS (`seder`) is **not** a goal (ADR 0051 superseded ADR 0009; `y57`/`tdt` are legacy
  container epics). Pick concrete tasks, not container epics, from `bd ready`.
- ADR 0053 exclusions for tables, embeds and forms were later partially reopened by ADR 0062 (tables,
  video/map embeds), ADR 0065 (`video` field) and ADR 0059 (forms), and approval shipped in ADR 0067. Do not
  trust stale "not planned" prose in old notes over current `parity.md` and `CHANGELOG.md`. `location`/
  geocoding remains out of scope without a concrete customer need and a new ADR.
- **ADR 0070 (incremental snapshot sync) and ADR 0075 (snapshot contract + `html` map) are Accepted
  and implemented** (ADRs 0075 and 0070 accepted by the owner on 2026-12-28; `umlaut-hra`, `umlaut-8wq`,
  `umlaut-ic8.3` closed). Publish/unpublish/trash/delete deliver per-record deltas after releasing the
  content write lock, with durable `public_sync_jobs` markers and `public_copy_pending` in API responses;
  `SyncPublic` and `Service.ReconcilePublic` reconcile.
- **Owner accepted ADRs 0069, 0071, 0072, 0073 and 0074 on 2026-12-28** (owner decision gates `umlaut-6ow`
  and `umlaut-8xt` are closed). Implementation is built on stacked local Gitflow branches (each ADR's header
  flipped to `Accepted` in its own contract-first commit; test-first, `task check` and LocalStack green):
  1. `feat/change-webhooks` — ADR 0074 change webhooks (`umlaut-tdt.29` closed, ADR header `Accepted`);
  2. `feat/scheduled-publication` (stacked on 1) — ADR 0073 scheduled publication (`umlaut-tdt.18` closed);
  3. `feat/snapshot-public-media` (stacked on 2) — ADR 0069 public media on snapshot (`umlaut-ic8.2` closed);
  4. `feat/schema-cli-gate` (stacked on 3) — ADR 0071 DynamoDB schema gate + `umlaut schema apply`/`reconcile` CLI
     (`umlaut-ic8.4` closed; header `Accepted` in contract commit `d41a8e5`);
  5. `feat/lambda-edge-ses` (stacked on 4) — ADR 0072 Lambda CloudFront/WAF origin secret, Secrets
     Manager, OIDC env, public forms boundary and SES v2 mail, plus synchronous password-reset mail
     (`umlaut-ic8.5` and `umlaut-02c` closed; contract commit `236f224`).
  All five waves (1–5) are BUILT on local stacked branches; the stack awaits batch merge `--no-ff` and push
  approval from the owner (then merge in order 1 -> 2 -> 3 -> 4 -> 5 into develop, then main). Webhooks and scheduled publication share the post-commit
  public-change seam with snapshot sync (outside the write lock). **Only the human owner may accept further
  ADRs or close `umlaut-ic8.1` (AWS account + budget consent)** — an agent must never self-accept a future
  Proposed ADR. Beads are LOCAL-ONLY (never `bd dolt push` or push `refs/dolt/*`).
- **IaC verification and AWS state:** `deploy/lambda.yaml` passes `cfn-lint` `1.64.0` (pinned step in CI `check`
  with `--ignore-checks W3002` for `aws cloudformation package`). DynamoDB transactions need
  `GetItem`/`PutItem`/`UpdateItem`/`DeleteItem`/`ConditionCheckItem` IAM actions — there is **no**
  `dynamodb:TransactWriteItems` IAM action (verified against AWS IAM docs). Secrets Manager secrets use
  `!Sub "{{resolve:secretsmanager:${Secret}:SecretString}}"` (`Ref` = ARN; `GetAtt .Arn` is invalid for
  SecretsManager::Secret — `GetAtt Id` is ARN). WAFv2 `Scope: CLOUDFRONT` WebACLs deploy in `us-east-1` and have
  fixed monthly cost (~$5 base). Templates have **not** been deployed to a real AWS account yet (`umlaut-ic8.1`).
- **External SSGs own consumer pages, umlaut owns the delivery contract (owner decision 2026-12-28).**
  Astro/Hugo/Eleventy projects own HTML templates, CSS, URL structure and builds — umlaut never builds
  consumer themes or page renderers. The snapshot delivery contract (ADR 0075) is fixed by JSON Schemas +
  golden fixtures in `contracts/snapshot/`, `snapshot_version` in `manifest.json` and the `html` map of
  rendered rich-text HTML via `richtext.RenderHTML` alongside unchanged `data` (see
  `documentation/reference/snapshot.md`). Changes to that format are contract-first and versioned.
- Milestone `umlaut-ic8` ("First real static site on AWS end to end") is the current proof target; its
  deployment tasks (`umlaut-a6m`, `umlaut-jw8`, `umlaut-34n`) are blocked on owner AWS account + budget
  consent (`umlaut-ic8.1`). Do not claim them or start billable AWS resources without owner consent.
- Dated review evidence (file:line findings): `documentation/research/0002-architecture-and-roadmap-review-2026-12-28.md`.
  Do not edit a past review note after the fact; write a new numbered note or update live docs (`roadmap.md`,
  `parity.md`, beads). Do not put "Stage N" numbers into bead notes — reference milestone/epic IDs.
- Persistent `bd prime` memories exist for direction (`direction-aws-first`) and gate coverage
  (`quality-gates-scope`); `bd prime` prints them at session start.

<!-- BEGIN BEADS INTEGRATION v:1 profile:full hash:9c890b20 -->
## Issue Tracking with bd (beads)

**IMPORTANT**: This project uses **bd (beads)** for ALL issue tracking. Do NOT use markdown TODOs, task lists, or other tracking methods.

### Why bd?

- Dependency-aware: Track blockers and relationships between issues
- Git-friendly: Dolt-powered version control with native sync
- Agent-optimized: JSON output, ready work detection, discovered-from links
- Prevents duplicate tracking systems and confusion

### Quick Start

**Check for ready work:**

```bash
bd ready --json
```

**Create new issues:**

```bash
bd create "Issue title" --description="Detailed context" -t bug|feature|task -p 0-4 --json
bd create "Issue title" --description="What this issue is about" -p 1 --deps discovered-from:bd-123 --json
```

**Claim and update:**

```bash
bd update <id> --claim --json
bd update bd-42 --priority 1 --json
```

**Complete work:**

```bash
bd close bd-42 --reason "Completed" --json
```

### Issue Types

- `bug` - Something broken
- `feature` - New functionality
- `task` - Work item (tests, docs, refactoring)
- `epic` - Large feature with subtasks
- `chore` - Maintenance (dependencies, tooling)

### Priorities

- `0` - Critical (security, data loss, broken builds)
- `1` - High (major features, important bugs)
- `2` - Medium (default, nice-to-have)
- `3` - Low (polish, optimization)
- `4` - Backlog (future ideas)

### Workflow for AI Agents

1. **Check ready work**: `bd ready` shows unblocked issues
2. **Claim your task atomically**: `bd update <id> --claim`
3. **Work on it**: Implement, test, document
4. **Discover new work?** Create linked issue:
   - `bd create "Found bug" --description="Details about what was found" -p 1 --deps discovered-from:<parent-id>`
5. **Complete**: `bd close <id> --reason "Done"`

### Quality
- Use `--acceptance` and `--design` fields when creating issues
- Use `--validate` to check description completeness

### Lifecycle
- `bd defer <id>` / `bd supersede <id>` for issue management
- `bd stale` / `bd orphans` / `bd lint` for hygiene
- `bd human <id>` to flag for human decisions
- `bd formula list` / `bd mol pour <name>` for structured workflows

### Sync

bd stores issue history in Dolt:

- Each write auto-commits to Dolt history
- Do not treat `.beads/issues.jsonl` as the sync protocol

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/core-concepts/sync-concepts.md for details and anti-patterns.

### Important Rules

- ✅ Use bd for ALL task tracking
- ✅ Always use `--json` flag for programmatic use
- ✅ Link discovered work with `discovered-from` dependencies
- ✅ Check `bd ready` before asking "what should I work on?"
- ❌ Do NOT create markdown TODO lists
- ❌ Do NOT use external issue trackers
- ❌ Do NOT duplicate tracking systems

For more details, see README.md and https://github.com/gastownhall/beads/blob/main/docs/getting-started/quickstart.md.

## Agent Context Profiles

The managed Beads block is task-tracking guidance, not permission to override repository, user, or orchestrator instructions.

- **Conservative (default)**: Use `bd` for task tracking. Do not run git commits, git pushes, or Dolt remote sync unless explicitly asked. At handoff, report changed files, validation, and suggested next commands.
- **Minimal**: Keep tool instruction files as pointers to `bd prime`; use the same conservative git policy unless active instructions say otherwise.
- **Team-maintainer**: Only when the repository explicitly opts in, agents may close beads, run quality gates, commit, and push as part of session close. A current "do not commit" or "do not push" instruction still wins.

## Session Completion

This protocol applies when ending a Beads implementation workflow. It is subordinate to explicit user, repository, and orchestrator instructions.

1. **File issues for remaining work** - Create beads for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **Handle git/sync by active profile**:
   ```bash
   # Conservative/minimal/default: report status and proposed commands; wait for approval.
   git status

   # Team-maintainer opt-in only, unless current instructions forbid it:
   git pull --rebase
   git push
   git status
   ```
5. **Hand off** - Summarize changes, validation, issue status, and any blocked sync/commit/push step

**Critical rules:**
- Explicit user or orchestrator instructions override this Beads block.
- Do not commit or push without clear authority from the active profile or the current user request.
- If a required sync or push is blocked, stop and report the exact command and error.

<!-- END BEADS INTEGRATION -->

<!-- BEGIN BEADS CODEX SETUP: generated by bd setup codex -->
## Beads Issue Tracker

Use Beads (`bd`) for durable task tracking in repositories that include it. Use the `beads` skill at `.agents/skills/beads/SKILL.md` (project install) or `~/.agents/skills/beads/SKILL.md` (global install) for Beads workflow guidance, then use the `bd` CLI for issue operations.

### Quick Reference

```bash
bd ready                # Find available work
bd show <id>            # View issue details
bd update <id> --claim  # Claim work
bd close <id>           # Complete work
bd prime                # Refresh Beads context
```

### Rules

- Use `bd` for all task tracking; do not create markdown TODO lists.
- Run `bd prime` when Beads context is missing or stale. Codex 0.129.0+ can load Beads context automatically through native hooks; use `/hooks` to inspect or toggle them.
- Keep persistent project memory in Beads via `bd remember`; do not create ad hoc memory files.

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/core-concepts/sync-concepts.md for details and anti-patterns.
<!-- END BEADS CODEX SETUP -->

## Project guidance (umlaut)

Go module `github.com/guttenbergovitz/umlaut`, toolchain pinned by the `go` line in `go.mod`.
Product scope is defined by ADR 0051 (AWS-first serverless, static public plane), ADR 0052 (declared access
patterns) and ADR 0053 (scope trim), as amended by later **Accepted** ADRs (e.g. 0059, 0062, 0065, 0067).
Live summaries are `documentation/product/roadmap.md` and `parity.md`. Do not invent scope beyond those;
record open questions as beads and put structural proposals in `Proposed` ADRs for the owner to accept.

### Quality gates

Run `task check` before saying a change is done. It runs formatting (`gofmt`), `go vet`,
`golangci-lint` (pinned version), `go test -race`, and `govulncheck` (pinned version). A failing gate is a
failing change; report the output instead of working around it.

`task check` covers memory and SQLite only. CI runs additional jobs alongside `check`/`docs`:
`localstack` (DynamoDB/S3 suites against LocalStack, failing on skipped tests) and `playwright` (Chromium
browser flows on SQLite). None of them runs inside `task check`.

For local runs touching `dynamostore`, `s3store` or slug claims, start LocalStack with `task dev:up` (if not
already running) and run:

```sh
UMLAUT_DYNAMODB_ENDPOINT=http://127.0.0.1:4566 go test -race ./internal/store/dynamostore/...
task dev:test-s3
```
Browser tests: run `task test:e2e` (or `cd e2e && npx playwright test`) when touching `internal/admin` or
`internal/ui` flows and report honestly if Playwright was not run.

Never claim an unexecuted check passed.

### Git

- Gitflow: `main` for releases, `develop` for integration.
- Create a `feat/`, `fix/`, `chore/`, `docs/` or `test/` branch from `develop` before the
  first commit. Never commit on `develop` or `main` directly.
- Semantic commit subjects (`feat:`, `fix:`, `chore:`, `docs:`, `test:`, `refactor:`).
- Do not add attribution lines, AI tool names or co-author trailers to commits or pull requests.
- Merge with `--no-ff`, delete the branch, and push only when the user asks.
- Remote `origin` (`https://github.com/guttenbergovitz/umlaut.git`) exists. Never push branches or tags,
  merge to `main` or publish a release without an explicit owner request.
- **Beads stay local only.** Never run `bd dolt push`, `bd dolt remote add` or push `refs/dolt/*` to a git
  remote: `origin` is a public GitHub repo and the issue database history (notes, past edits, owner emails)
  must not be published. `bd` writes are already persisted locally in `.beads/dolt` (ignored by git). The
  generic `bd dolt push/pull` sync text in the managed Beads boilerplate below describes optional tooling
  capability, not this project's practice — do not act on it.
- Release flow: merge `develop` to `main` with `--no-ff`, tag the release on `main`, **and merge `main` back
  into `develop`** before starting further work. Tags on `main` otherwise are not ancestors of `develop` and
  `git describe` (used by `Taskfile.yml` `VERSION`) reports an old tag like `v0.8.0` on `develop` builds
  (`umlaut-2tx`).

### Process

- Contract first (ADR 0002). A change to the content model or to the API starts with its
  contract in `contracts/`, in its own commit, before the code that implements it.
- Test first (ADR 0003). Write a test for the behaviour and see it fail for the expected
  reason. Then write the smallest code that passes it. Name tests after the behaviour:
  `Test<Subject>_<Behaviour>`.
- A bug fix starts with a test that reproduces the bug.
- A decision that changes structure, dependencies, data, the API or operations gets an ADR in
  `documentation/adr/` before the implementation. Use the template and the process in
  `documentation/adr/README.md`.
- Describe the current state in `documentation/architecture/` and `documentation/reference/`.
  Describe why in `documentation/adr/`. Do not write progress reports there; use beads.
- Contract-first also means Accepted ADRs and `contracts/` must not contradict shipped code. If they do,
  either implement the contract first or amend the ADR through a new Accepted ADR — never silently leave
  both disagreeing.
- When a change ships a feature or alters scope, update `documentation/product/parity.md` (and
  `documentation/product/roadmap.md` if order changes) **in the same change**, run `task docs:generate`
  to regenerate `site/content/roadmap/`, `site/data/progress.yaml`, the endpoint table (`api-endpoints.md`),
  the ADR lists (`documentation/adr/README.md` and `decisions.md`) and `architecture.md` (from
  `overview.md`), and update the bead. Do not edit generated `site/` files or the README ADR table by hand
  (`scripts/docsgen` tests cover the generator). Run `task docs:build` (requires Hugo at `.hugo-version`)
  for site changes. Do not leave `parity.md` several releases behind the changelog.
- Track work in beads (`bd`), not markdown TODO files. Do not close a bead whose acceptance criteria are
  not met (narrow stale scope explicitly with owner or leave it open with notes explaining what shipped).

### Tooling

- Do not add developer tools to `go.mod` with the `tool` directive. It pulls a large module
  graph into every checkout. Run tools at a pinned version from the Taskfile instead.
- Agent skills (`.agents/`) and cursor rules (`.cursor/rules/`) are tracked.
- Go guidance for this repository is in `.agents/skills/go-idioms/SKILL.md`. Read it before
  writing or reviewing Go code.
- Local agent hooks and settings (`.claude/`, `.codex/`, `.cursor/hooks.json`) are not tracked.
