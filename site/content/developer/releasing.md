---
title: "Releasing"
description: "How a version of umlaut is cut, tagged and kept in sync across main and develop."
weight: 50
---

Releases follow semantic versioning. Until 1.0 the API and content model may change in minor releases; each release notes that in its `CHANGELOG.md` section.

Only cut a release when the owner explicitly asks (per `AGENTS.md` conservative git policy: no commits, merges to `main`, tags or pushes without owner approval).

## Checklist

1. Integrate work into `develop` (`--no-ff` merges of `feat/`/`fix/`/`docs/` branches) and check `task check` and `task docs:build` pass (Hugo version pinned in `.hugo-version`).
2. **Update status documents with the release's features:** verify `documentation/product/parity.md` checkboxes reflect what actually shipped and that `documentation/product/roadmap.md` no longer lists just-shipped items as next up. Run `task docs:generate`.
3. Prepare a release branch `chore/release-vX.Y.Z` from `develop`. Add a `## vX.Y.Z` section at the top of `CHANGELOG.md` in the existing style — a short set of plain-language bullets grouped into one readable section describing what changed for an editor or user (see recent entries in `CHANGELOG.md`).
4. Merge `chore/release-vX.Y.Z` into `develop` with `--no-ff`, and merge `develop` into `main` with `--no-ff` (`Merge branch 'develop': vX.Y.Z`).
5. Tag `main` with an annotated tag `vX.Y.Z` and push `main` and the tag (after owner approval).
6. **Merge `main` back into `develop` immediately after tagging** (`git checkout develop && git merge --no-ff main`, push after approval). This keeps release tag commits as ancestors of `develop`. Without this merge-back, `git describe --tags` on `develop` cannot see recent tags and reports an ancient version (e.g. `v0.8.0-…`), which `task build` bakes into `bin/umlaut --version` and `/healthz`.
7. The public documentation site is published by `.github/workflows/pages.yml` when `main` changes under `site/` (and regenerated content is synced during the build).

A patch release covers fixes and polish. A minor release adds features. A major version (1.0 and after) is reserved for the stable API boundary.
