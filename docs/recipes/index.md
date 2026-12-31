---
description: "Practical AST Metrics guides for exploring a codebase, choosing tests, reviewing changes and keeping technical debt in check."
---

# Recipes

Pick the question closest to your task. Run the commands from the root of
a Git checkout and replace `main` with your base branch. For your first
report, follow the [Quickstart](../getting-started/first-execution.md).

## Get to know a project

- [Explore unfamiliar code in ten minutes](legacy.md) — follow a JSON response through Gin.
- [Find where knowledge is concentrated](ownership.md) — choose a pairing task for a new teammate.
- [Choose one function to simplify](refactor.md) — go from a hotspot to a specific branch.

## Make and review a change

- [Find tests affected by a change](related-tests.md) — follow direct and indirect dependencies.
- [Review a large or AI-generated patch](review.md) — look for a missing test update in the sample shop.
- [Break a dependency cycle](cycles.md) — remove the import that closes a loop.
- [Prepare a framework upgrade](upgrade.md) — find callers behind a wrapper.

## Work with your team

- [Keep new technical debt in check](debt.md) — choose a CI rule using recent changes.
- [Trace an architecture change](drift.md) — locate the commit that added a dependency.
- [Adopt AST Metrics on an existing project](migration.md) — compare results with your current tools.
- [Share your analysis](share.md) — publish a diagram, a review or a full report.

No checkout handy? Try a [sample review](../review.html#change-0)
or choose a [guide for your language](../languages/index.md).
