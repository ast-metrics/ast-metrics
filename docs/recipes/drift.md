---
description: "Compare two Git snapshots and trace a new dependency to the commit that introduced it."
---

# Trace an architecture change

A module that once handled storage now imports the web layer. When did
that start? Compare two committed snapshots from the repository root.

```bash
ast-metrics arch --since HEAD~5 --to HEAD -o changes.html
```

Use a tag or earlier commit instead of `HEAD~5` if you know the last
good release. Open the comparison and look for the new dependency.
Check whether a directory moved or a genuine import appeared.

[Try a release comparison on Jekyll](../gallery/jekyll/change.html).
The two maps each contain 23 links, yet the number of components depending
on `lib/jekyll/liquid_renderer` rises from nine to ten. The total alone
would hide that change.

## Locate the commit

```bash
ast-metrics arch --since HEAD~5 --to HEAD --trace -o trace.html
```

Open `trace.html` and inspect the commit associated with the link.
Tracing follows first parents, so a merged change can point to the merge
commit. A directory move can leave a link without a matching transition.

If the dependency was intentional, [update the architecture diagram](share.md).
If it introduced a cycle, [follow the path back](cycles.md) before moving code.
