---
description: "Pick one refactoring from a hotspot, check its tests and measure the result."
---

# Choose one function to simplify

A file near the top of **Hotspots** can contain dozens of functions.
Which one would you change first?

```bash
ast-metrics analyze --brief .
ast-metrics plan --explain
```

Look at the first suggestion. If the file is outside the area you own,
narrow the plan with `ast-metrics plan src/billing`, substituting your
directory. The [risk score](../metrics/risk.md) ranks files. The
[plan](../advanced-usage/changes.md) also considers importers, test links
and cycles, so the two lists can start in different places.

## Try one small change

Suppose a function scores 6 for cognitive complexity and one nested
condition contributes 3. Read the conditions above it. Could you return
early when an order is unpaid? See the
[before and after example](../metrics/cognitive-complexity.md).

1. [Find related tests](related-tests.md) and run them before editing.
2. Change just that condition and rerun the same tests.
3. Run `ast-metrics review --base HEAD -o review.html` before committing.
   Inspect the changed function's scores in the report.

If the cognitive score fell but the cyclomatic score stayed flat, the
function still makes the same number of decisions. Check that the early
return also preserved side effects such as logging and validation.
