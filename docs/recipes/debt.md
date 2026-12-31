---
description: "Measure technical debt in one module, distinguish existing hotspots from new regressions and choose a CI check."
---

# Keep new technical debt in check

A project can have hundreds of complex functions. For the next pull request,
ask a smaller question. Did we make any of those functions harder to change?

## Start with a branch

```bash
ast-metrics review --base main
```

Read the first finding. A function going from 10 to 22 has gained twelve
points of [cyclomatic complexity](../metrics/cyclomatic-complexity.md).
A function that was already at 22 and stayed there won't appear as a
complexity regression. If you want to tackle existing problems too, use
[the refactoring plan](refactor.md).

## Track one area over time

```bash
ast-metrics analyze --compare-with=main --report-html=report .
```

Open `report/index.html`. Use the same analyzer version, source paths
and exclusions in both runs. Record the revision and two observations.

| What changed? | What to check |
|---|---|
| More classes below MI 65 | Did you add classes, or did existing classes cross the threshold? |
| Maximum complexity rose | Which function accounts for it? Does a test cover the new case? |

Keep the file names alongside the numbers. A new small class can improve
the average while a frequently edited function becomes harder to follow.

## Choose a limit

Try a few advisory reviews. If high-severity regressions consistently
deserve a change, try `ast-metrics review --base main --fail-on high`
in [CI](../ci/github-actions.md). An incomplete analysis can also fail
this check. For team-specific limits on existing code, see
[rules and baselines](migration.md).
