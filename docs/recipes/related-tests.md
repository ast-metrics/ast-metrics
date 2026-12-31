---
description: "Trace a changed file to direct and indirect tests with ast-metrics impact and recognize gaps in static analysis."
---

# Find tests affected by a change

Before editing, pass the path you plan to change. Replace the example
with a file or directory in your repository.

```bash
ast-metrics impact --explain store/get.go
```

A path like this reads from the test toward the source.

```text
api/show_test.go → api/show.go → store/get.go
```

The test reaches the store through the API. A search limited to direct
imports (`--max-depth 1`) would miss that test. Open it and check which
response it expects when the store returns no result.

## After editing

```bash
ast-metrics impact --tests-only
ast-metrics impact --base main --tests-only
```

The first command covers uncommitted changes. The second includes changes
since the branch forked. Run the suggested tests with your usual test runner.

## What if the list is empty?

- Run `ast-metrics impact --explain` without `--tests-only` to see whether
  the analyzer found any callers. Changed files can be absent from the
  list of dependents because they are already part of the change.
- Check [your language's example](../languages/index.md) for test naming
  and import resolution. Dynamic imports and generated code can hide links.
- Check the [sample review](../review.html#watch-0-0) for another clue.
  A file often edited alongside the change may contain a relevant test
  even if the dependency graph has no path to it.

Use the full suite when the change affects a shared contract. Static links
alone cannot establish [runtime coverage](../metrics/test-quality.md).
