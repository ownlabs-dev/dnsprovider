---
type: Process
title: Contributing and releases
description: Pull requests to protected main with Conventional Commits and merge commits; wiki, README and this bundle updated in the same PR; releases by hand.
tags: [process, git, release]
sources:
  - id: agents
    resource: /AGENTS.md
    title: AGENTS.md
  - id: contributing
    resource: /CONTRIBUTING.md
    title: CONTRIBUTING.md
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T11:10:00Z }
---

# Rules

* `main` is protected by a repository ruleset like depot's: pull requests only (admins may bypass in a pull request, not by pushing), merge commits only, required checks `go`, `lint`, `commits`, no force pushes or deletion; merged branches are deleted. A second ruleset keeps release tags `v*` from being changed or deleted.[^agents]
* Conventional Commits for every commit and PR title; the release version is computed from them.
* Wiki, README and this bundle change in the same PR as the behaviour; the Wiki workflow copies `wiki/` to the GitHub wiki on every push to `main` that changes it (or run `gh workflow run wiki.yml`); validate the bundle with `uv run .claude/skills/validate/scripts/okf_validate.py .okf --strict`.
* A new provider: package with redacting Config, fake, conformance test, live test, docs.[^contributing]
* Releases by hand: `gh workflow run release.yml --ref main`.

[^agents]: AGENTS.md
[^contributing]: CONTRIBUTING.md
