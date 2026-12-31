---
description: "Understand the maintainability index, its comment weight, the thresholds and why some classes have no score."
---

# Maintainability index

**What made this code harder to change?** A lower maintainability index
(MI) can come from more executable lines, more decisions or a larger
vocabulary. Check the two rows under the index in `ast-metrics analyze .`.
If only **comment weight** changed, the underlying code score stayed the same.

## Read the summary

| Project index | Terminal label |
|---|---|
| Above 85 | Easy to maintain |
| Above 65 through 85 | Moderate |
| 65 or below | Hard to maintain |

The separate **Classes below the 65 threshold** count uses a strict cutoff.
A class scoring exactly 65 stays out of that count. Sort the Classes page
in the HTML report by MI to find the lowest scores, then check how often
those files [change](risk.md).

## Work through one example

Suppose a function has [Halstead volume](halstead.md) 100,
[cyclomatic complexity](cyclomatic-complexity.md) 5 and 10
[logical lines](volume.md). Two of its 20 physical lines are comments.

- The code alone scores **63.51**.
- The comment fraction is 2 / 20 = 0.10. This adds **23.53** points.
- The final score is **87.04** after rounding the sum.

The analyzer counts comment lines without judging their usefulness.
The added points can take the index **above 100**.

??? note "Reproduce the calculation"
    Use natural logarithms (`ln`) and radians for the sine.

    ```text
    raw = 171 − 5.2 × ln(volume) − 0.23 × cyclomatic − 16.2 × ln(LLOC)
    without comments = max(0, raw × 100 / 171)
    comment weight = 50 × sin(√(2.4 × CLOC / LOC))
    MI = without comments + comment weight
    ```

    With no physical lines, the comment weight is zero. When volume or LLOC
    is zero, the logarithm is undefined. A class containing only properties
    can therefore have no MI. Missing scores stay out of the average.

To track a change, [review your branch](../getting-started/review-changes.md).
For a project-specific floor, configure `min_maintainability` in the
[architecture ruleset](../ci/linting-architecture.md).
