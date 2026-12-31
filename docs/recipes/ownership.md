---
description: "Find frequently changed areas that depend on one contributor and choose a concrete pairing or onboarding task."
---

# Find knowledge concentrated in one person

Use a checkout with Git history. A shallow clone can make the author of
the latest commit look like the only contributor.

```bash
ast-metrics analyze --report-html=report .
```

Open **Team** in `report/index.html`. Choose an area where one contributor
accounts for at least half the activity. Check the number of changes too.
One person making two of three changes tells you less than one person
making forty of sixty.

## Pick a pairing task

1. Look for a file in that area under **Hotspots** in the terminal.
2. Ask who else has reviewed or supported that code. Git can miss both
   pairing and operational experience.
3. Pick one small change. Let a second contributor lead it while the
   regular maintainer explains the assumptions behind the code.

For example, pair on a payment limit change. Ask the second contributor
to [locate the relevant tests](related-tests.md) and explain what should
happen at the limit. Record the decision next to the test.

At the next review, check whether another teammate can make a similar
change independently. See [bus factor](../metrics/bus-factor.md) for
the calculation and its limits.
