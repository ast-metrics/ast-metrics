---
description: "Read the hotspot list and calculate the risk score from recent Git activity and complexity ranks."
---

# Risk score

**Which hard-to-change files do we keep editing?** Look under **Hotspots**
in `ast-metrics analyze .`. Here's an example from two source files in
AST Metrics itself.

```text
Hotspots (top 2, 1 file scoring 0.70 or more)
  1.00  internal/analyzer/volume/halstead_metrics_visitor.go  (MI 43, 4 commits)
  0.29  internal/analyzer/volume/loc_visitor.go  (MI 88, 3 commits)
```

Both files changed several times. The first is also harder to maintain.
Start there and use [the refactoring plan](../advanced-usage/changes.md)
to find a specific function to inspect.

The list can include files below **0.70**. The heading counts how many
reach that threshold. A “Refactor hotspot” suggestion also requires at least
**three commits** and excludes tests.

## How the score works

AST Metrics ranks two measurements against the production code in this analysis.

1. **Churn** counts commits touching the file over the past year. A shallow
   Git checkout can hide most of those changes.
2. **Complexity** uses the least maintainable measured class in the file.
   Classes are ranked by `128 − maintainability index`, so a lower
   [index](maintainability-index.md) ranks higher. If no class has an index,
   the analyzer uses the file's [cyclomatic complexity](cyclomatic-complexity.md)
   rank instead.

For each measurement, sort positive values from lowest to highest. Divide
each position by the number of values. Ties share their average position.
For example, commit counts of 1, 1, 3 and 5 give ranks of 0.375, 0.375,
0.75 and 1. A zero gets rank zero and stays out of the sorted list.
Tests can receive scores without changing the production ranks.

## Work through the example

In the two-file example, the first file ranks first on both measures
(both ranks are 1). The second has ranks of 0.5 and 0.5. The score measures
how close each file is to the highest possible pair of ranks.

```text
risk = max(0, 1 − √((1 − churn rank)² + (1 − complexity rank)²))
     = 1 − √(0.5² + 0.5²)
     ≈ 0.29 for the second file
```

A score of **1** means the file tops both rankings. It says nothing about
the probability of a bug. Analyzing a subdirectory can change a file's score
even if its contents stay the same, because the comparison group changes.
