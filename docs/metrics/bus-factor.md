---
description: "How the bus factor counts contributions in Git and what it can tell you about shared ownership."
---

# Bus factor

**How concentrated are recent changes?** A bus factor of one means a
single author accounts for roughly half or more of the recorded activity.
Other people may know the code through reviews, pairing or earlier work.

## Count it yourself

AST Metrics reads the commit history attached to each analyzed file.
A commit touching three files contributes three entries. Group the entries
by author and add the largest counts first.

| Author | Entries | Running total |
|---|---|---|
| Alex | 8 | 8 |
| Sam | 6 | 14 |
| Lee | 6 | 20 |

Half of 20 is 10. Alex alone falls short. Alex and Sam reach 14, so
the bus factor is **2**.

For the project, the halfway target rounds down when the total is odd.
For a [community](community-detection.md), the calculation requires at
least half and excludes tests and test support files. A file belongs to
the community holding most of its units. A project with many contributors
can still have one person making most changes to a particular area.

## Use it in a review

```bash
ast-metrics analyze --report-html=report --open-html .
```

Open **Team** and check whether an area with concentrated ownership also
contains [hotspots](risk.md). If so, invite another developer to pair on
the next change and document the decisions behind it. Check the available
Git history first. A shallow clone or a handful of commits gives little
evidence about who usually works there.
