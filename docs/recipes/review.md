---
description: "Review a large or AI-generated patch for cycles, harder functions and missing test updates."
---

# Review a large or AI-generated patch

Start with the uncommitted edits from a coding session.

```bash
ast-metrics review --base HEAD -o review.html
ast-metrics impact --tests-only
```

For a whole branch, use `--base main` on both commands. Open the HTML
file and check three things before reading the rest of the diff.

1. **Did an import close a cycle?** Follow the [path back](cycles.md).
   Ask what data the new dependency supplies.
2. **Did a function become harder to follow?** Expand the score and find
   the line with the largest nesting cost. Decide whether an early return
   would make the rule easier to read.
3. **Did a related test stay untouched?** In the [sample review](../review.html#watch-0-0),
   a payment limit changes from 10 to 11. The test changed alongside the
   code in eight of the previous ten edits. Check what it expects at
   the boundary.

Run the tests and verify the behavior against the original request.
A clean review can still miss a wrong limit. If the report lists parse
errors, check [which files were compared](../getting-started/review-changes.md).

[Share the findings](share.md) or [repeat the review on pull requests](../ci/github-actions.md).
