---
description: "Compare two versions of your code with ast-metrics analyze --compare-with and see how metrics evolved between branches, tags or commits."
---

# Comparing two versions of your code

When you are working on a project, you may want to compare two versions of your code to see how the complexity has evolved over time.

With AST Metrics, you can use the `--compare-with` option to compare two versions of your code.

```console
ast-metrics analyze --compare-with=main
```

This command will compare the current branch with the `main` branch. You can replace `main` with any branch, tag, or commit hash.

!!! tip "Reviewing a pull request?"

    To review the changes of a branch or pull request, [`ast-metrics review`](../getting-started/review-changes.md) is usually the better choice: it reports only new or worsened findings. `--compare-with` is meant for comparing two full versions of the project.


## Find when a dependency appeared

`analyze --compare-with` reads the other revision in a temporary Git
worktree. Your checkout stays on its current branch. For a closer look
at dependencies, choose the comparison that matches your question.

| Question | Command |
|---|---|
| What changed since this branch forked, including local edits? | `ast-metrics arch --since main -o changes.html` |
| How do two committed snapshots differ? | `ast-metrics arch --since main --to HEAD -o changes.html` |
| Which commit added or removed a link? | `ast-metrics arch --since HEAD~5 --to HEAD --trace -o changes.html` |

With `--to`, the comparison uses the exact revisions and excludes local edits.
Tracing follows first parents, so a change brought in by a merge appears on
the merge commit. Start with a short range to keep the replay quick.
