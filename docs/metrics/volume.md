---
description: "Volume metrics count lines of code, logical lines and comments: the baseline every other metric builds on."
---

# Volume

Use physical lines to estimate how much code you need to read and logical
lines to see where instructions begin. For operators and operands, see
[Halstead metrics](halstead.md).

## The three counters

Take this file:

```typescript
// Applies the yearly discount policy.
export function discount(order: Order): number {
  // VIPs always get 10%.
  if (order.customer.isVip) {
    return order.total * 0.10;
  }

  return 0;
}
```

AST Metrics counts it three ways:

- **LOC (lines of code)**: 9. Every line, including comments and blanks. This
  is the size of the file as your eyes experience it.
- **LLOC (logical lines of code)** counts 3 distinct lines where instructions
  start (the `if` and two returns). Two statements on the same line count
  once. A statement spread over several lines also counts once.
- **CLOC (comment lines of code)** counts 2 comment-only lines. A comment
  after code adds nothing to CLOC. Documentation blocks include their
  delimiters, and Python docstrings count as documentation.

## How to read it

If LOC rises while LLOC stays flat, look for new comments, declarations or
formatting changes. If both rise, check whether the extra instructions also
added [decisions](cyclomatic-complexity.md).

On [Monolog](../getting-started/your-first-analysis.md), the analysis counts
14 936 production lines, of which 3 041 are logical. The biggest file,
`Logger.php`, is 751 lines: five times the size of an average file in the
project, which is exactly why the other metrics keep an eye on it.

## See it on your code

```bash
ast-metrics analyze .
```

The `Size` block of the summary gives the project totals, split between
production and test code. In the HTML report, the code map on the overview
page draws every class as a bubble whose **size is its LOC**: the big bubbles
are your big files, no table needed.

## Keep it in check

The `volume` ruleset turns size into [lint rules](../ci/linting-architecture.md):

```bash
ast-metrics ruleset add volume
```

It gives you `max_loc` and `max_logical_loc` per file, `max_loc_by_method`,
`max_methods_per_class`, `max_parameters_per_method` and `max_nested_blocks`,
with thresholds you can adjust in `.ast-metrics.yaml`. On a pull request,
[`ast-metrics review`](../getting-started/review-changes.md) only flags the
files your branch made bigger than the rules allow.
