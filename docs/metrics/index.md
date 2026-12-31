---
description: "Find the metric behind a report number, work through an example and choose what to investigate next."
---

# Metrics guide

If you have ten minutes, run `ast-metrics analyze --brief .` for three places
to start. Run `ast-metrics analyze .` for the detailed breakdown. Sections
depend on what the analyzer can measure, including the Git history available
in your checkout.

## What should I look at first?

| Your question | Start here | What to look for |
|---|---|---|
| Where do difficult changes keep happening? | [Risk score](risk.md) | Files high in both complexity and recent commits |
| Which function should I simplify? | [Cyclomatic complexity](cyclomatic-complexity.md) | The highest decision count, even if the average is low |
| Why is that function hard to follow? | [Cognitive complexity](cognitive-complexity.md) | Branches nested inside other branches |
| How big is this change? | [Volume](volume.md) | Physical, logical and comment lines (LOC, LLOC, CLOC) |
| What does “estimated bugs” mean? | [Halstead metrics](halstead.md) | Vocabulary, length, volume, difficulty, effort and time |
| Why did the score drop? | [Maintainability index](maintainability-index.md) | The score without comments and the comment weight |

## What else could a change affect?

| Your question | Start here | What to look for |
|---|---|---|
| Does this class have several jobs? | [Cohesion (LCOM4)](lcom4.md) | Disconnected groups of methods |
| Who depends on it? | [Coupling and instability](coupling.md) | Incoming and outgoing dependencies |
| Which tests should I inspect? | [Test quality](test-quality.md) | Traceability, fan-out, depth, isolation, god tests and orphan weight |
| Where do modules depend on each other? | [Architecture map](architecture-map.md) | Layers, cycles and the shared kernel |
| Do teams change these modules together? | [Community detection](community-detection.md) | Internal dependencies and commits crossing boundaries |
| Who has worked here recently? | [Bus factor](bus-factor.md) | How concentrated the changes are |

## From a number to a decision

Follow the [first analysis tutorial](../getting-started/your-first-analysis.md)
to read a real report. For a change you're about to make, see
[what's new](../advanced-usage/changes.md) to rank refactorings, follow
dependencies to tests and compare revisions. Once you know which thresholds
work for your project, choose [lint rules](../ci/linting-architecture.md).

Browse [step-by-step recipes](../recipes/index.md) or [examples by language](../languages/index.md).
