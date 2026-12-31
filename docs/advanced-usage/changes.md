---
description: "Use plan, impact, review and arch to choose a refactoring, find tests and check the result."
---

# What's new in AST Metrics

The full breakdown is back by default in `ast-metrics analyze .`.
Use `ast-metrics analyze --brief .` for three starting points.
The [hotspot score](../metrics/risk.md) now runs from 0 to 1, so compare
older reports by rerunning both revisions with the same version.

## Pick a refactoring

Run these commands from the repository root. Replace `src/billing` with
a directory in your project.

```bash
ast-metrics plan --explain
ast-metrics plan --limit 5 -o plan.md src/billing
```

The first command explains the top three suggestions. The second saves
up to five for one directory. A suggestion points to a function or an
import involved in a cycle. **Priority** helps you choose where to start.
**Effort** estimates the size of the change in relative terms.

??? note "How plan ranks candidates"
    A candidate needs cognitive complexity of at least 5, cyclomatic
    complexity of at least 6, or an import involved in a cycle.

    | Contribution | Points |
    |---|---|
    | [Cognitive complexity](../metrics/cognitive-complexity.md) | Up to 25 |
    | Cyclomatic complexity minus one | Up to 10 |
    | Commits over the past year | Up to 20 |
    | Source files importing the file directly | Up to 15 |
    | Import involved in a cycle | +10 |
    | No direct test imports | +6 |
    | One author made at least 80% of five or more commits | +5 |

    For example, cognitive 7, cyclomatic 5, three commits and one importer
    give 7 + 4 + 3 + 1 = **15** points before bonuses.

    Effort is large for a cycle, at least ten importers or cyclomatic
    complexity of 20 or more. Otherwise, three importers or cyclomatic
    complexity of 10 suffice for medium. The rest are small.

## Find tests before editing

```bash
ast-metrics impact --explain src/billing
ast-metrics impact --base main --tests-only
```

The first command follows dependencies from a directory and shows why each
file appears. The second suggests tests for changes since your branch split
from `main`. With no arguments, `impact` looks at staged, unstaged and
untracked changes against `HEAD`. Run the suggested tests yourself.
Dynamic calls can escape static analysis.

## Check the result

```bash
ast-metrics review --base main -o review.html
ast-metrics arch --since main -o changes.html
```

Open [the review](../getting-started/review-changes.md) to see findings by
severity and the lines that added complexity. The architecture comparison
shows dependencies before and after the change. It also highlights files
often edited together. If a related file stayed untouched, check whether
it needs an update.

To locate the commit that introduced a dependency, see
[comparing revisions](compare-versions.md). To ask an agent for affected
files and tests, use [the MCP server](../ai/mcp-server.md).

## Language support

The [language list](../getting-started/index.md#supported-languages)
includes C++ and Ruby. Support for Rattle (`.rt`) is experimental.
