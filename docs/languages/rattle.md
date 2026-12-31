---
description: "Try experimental Rattle analysis on .rt files and see which constructs contribute to complexity."
---

# Static analysis for Rattle

**Experimental support** covers `.rt` files in builds with the Rattle parser.
Start with a small function and check that the summary includes your files.

```bash
ast-metrics analyze --report-html=report .
```

## Count the decisions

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

The [cyclomatic complexity](../metrics/cyclomatic-complexity.md) is **3**.
Count one entry, one `if` and one `&&`. The precondition adds no decision.
Contracts and proof annotations also stay out of the logical line count.

Files ending in `_test.rt` are recognized as tests. Resolution of Rattle
modules and crates is incomplete, so an empty dependency list gives little
evidence about callers in other files.
