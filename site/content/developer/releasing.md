---
title: "Releasing"
description: "How a version of umlaut is cut, tagged and published."
weight: 50
---

Versions follow semantic versioning. Until 1.0 the API and the content model may still change, and each
release says so in its changelog section.

1. Integrate work into `develop`, and check `task check` passes.
2. Add a section to `CHANGELOG.md` with the new version, the changes grouped by type, and their commit hashes.
3. Merge `develop` into `main` with a merge commit (`--no-ff`).
4. Tag `main` with an annotated tag, `vMAJOR.MINOR.PATCH`, and push the tag.
5. The documentation site is published by the Pages workflow when `main` changes under `site/`.

A patch release covers fixes and documentation only. A minor release adds features. A major release is
reserved for breaking changes after 1.0.
