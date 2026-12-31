---
description: "Short AST Metrics recipes for finding tests, breaking dependency cycles, planning refactoring and sharing a review."
---

# Recipes

Pick a task. Each recipe gives you a command to run from the root of a
Git checkout and a way to check the result. Replace `main` with your base
branch if it has a different name.

| I want to… | Start with |
|---|---|
| [Choose one function to simplify](refactor.md) | `ast-metrics plan --explain` |
| [Find tests affected by a change](related-tests.md) | `ast-metrics impact --explain` |
| [Break a dependency cycle](cycles.md) | `ast-metrics arch --since main` |
| [Review a large or AI-generated patch](review.md) | `ast-metrics review --base main` |
| [Move an existing project to AST Metrics](migration.md) | `ast-metrics analyze --brief .` |
| [Share a diagram, a review or a full report](share.md) | `ast-metrics arch -o architecture.svg` |

No checkout handy? Start with the [sample review](../review.html#change-0)
or choose a [guide for your language](../languages/index.md).
