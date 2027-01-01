---
description: "Try experimental Rattle analysis on .rt files and see which constructs contribute to complexity."
---

# Static analysis for Rattle

AST Metrics has **experimental** support for Rattle (`.rt`). Try measuring
the same function with and without a precondition.

## Analyze a Rattle file

Save this function as `limit.rt` in an empty directory.

```text
pub fn limit(x: usize, max: usize) -> usize
    requires { 0 < max }
{
    if x > max && max > 0 {
        return max;
    }
    x
}
```

Run AST Metrics from that directory using a build with the Rattle parser.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and select the **Rattle** tab. The terminal summary
also shows the complexity and logical line count for this single file.

## Count the decisions

The [cyclomatic complexity](../metrics/cyclomatic-complexity.md) of `limit`
is **3**. Count one entry, one `if` and one `&&`.

Remove the `requires` line and run the command again. The complexity stays
at **3** and the function still has **3 logical lines**. AST Metrics excludes
contracts and proof annotations from both counts.

## Which tests depend on this file?

AST Metrics recognizes files ending in `_test.rt` as tests. Rattle module
and crate resolution is incomplete, so a test can call `limit` without
appearing in the dependency list. Search for `limit(` in your test files
before deciding which [related tests](../recipes/related-tests.md) to run.
