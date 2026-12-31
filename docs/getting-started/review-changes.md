---
description: "ast-metrics review compares your branch with its base and reports only new or worsened findings, never existing debt."
---

# Reviewing your changes

Run a review from your Git repository to find new cycles, functions that
became harder to follow and new violations of your project rules.

```bash
ast-metrics review
ast-metrics review --base HEAD
ast-metrics review --base main -o changes.html
```

The first command includes changes since the branch forked and local edits.
The second focuses on uncommitted changes. The third saves an interactive
report. Open a finding to inspect the file, the function and the lines that
contribute to its [complexity](../metrics/cognitive-complexity.md).

[Try the sample shop review](../review.html#watch-0-0). In this example, the payment limit changed from 10 to 11. The test file changed alongside the payment code in eight of the previous ten edits. This time it stayed untouched. Inspect the expected value before deciding whether to update the test.

The suggestion comes from Git history. AST Metrics does not run the test or compare those values.

## How severe is a change?

A function going from 10 to 22 and one going from 21 to 22 end at the same
score. The first jump is **high** severity (+12), the second **low** (+1).
The default rules below use [cyclomatic complexity](../metrics/cyclomatic-complexity.md).

| Change | Severity |
|---|---|
| Final score below 10 | No complexity finding |
| New function scoring 10 to 24 | Medium |
| New function scoring 25 or more | High |
| Existing function increases by 1 or 2 to at least 10 | Low |
| Increase of 3 to 9 to at least 10 | Medium, or high if it crosses from below 25 to 25 or more |
| Increase of 10 or more | High |

An import that closes a new dependency cycle between components is high
severity. Project rules keep their configured severity.

## Choosing the base

Without `--base`, AST Metrics tries `origin/main`, `origin/master`, `main`, then
`master`. Pass it explicitly when your default branch differs, or to review against
any branch, tag or commit:

```bash
ast-metrics review --base=develop
ast-metrics review --base=HEAD~5
```

## Making it blocking

Once your team trusts the signal, turn the review into a gate with `--fail-on`:

```bash
ast-metrics review --fail-on=high
```

| Value | The command fails when... |
|---|---|
| `never` (default) | never. The review only informs. |
| `high` | a high-severity regression appears. |
| `medium` | a medium or high regression appears. |
| `any` | any regression appears, including low ones. |

If a previously readable file stops parsing, the review lists it and skips
the comparison for that file. Any blocking setting also fails an incomplete
analysis after writing the reports. Check `parseErrors` in the JSON output.

## Save or expand the review

```bash
ast-metrics review --limit 0
ast-metrics review -o review.md
ast-metrics review -o review.json
ast-metrics review -o review.sarif
```

The terminal shows five regressions by default. Use `--limit 0` to see them
all. JSON also includes improvements. For a comparison of the whole project,
see [comparing revisions](../advanced-usage/compare-versions.md).

!!! tip "Architecture rules count too"
    If your project has an [`.ast-metrics.yaml`](../ci/linting-architecture.md) with
    requirements (forbidden dependencies, complexity budgets, and so on), the review
    also reports the **new** violations your branch introduces, and only those.

## In your pipeline

This is exactly what runs on your pull requests when you install the
[GitHub Action](../ci/github-actions.md), which needs a single line of YAML. See also
[GitLab CI](../ci/gitlab-ci.md).

[Review a large patch](../recipes/review.md) or [share a finding](../recipes/share.md).
