---
description: "Try AST Metrics alongside PhpMetrics, SonarQube, CodeScene, PHPStan or ESLint and choose a first CI rule."
---

# Adopt AST Metrics on an existing project

Start with a change your team remembers. Pick a pull request where a
dependency surprised someone or a test was missed. Keep the existing
checks running while you try the same change with AST Metrics.

## Match the question to the report

| Current workflow | First comparison | What to keep checking separately |
|---|---|---|
| PhpMetrics | Open the same [PHP](../languages/php.md) classes and compare complexity, cohesion and maintainability. | Verify how each tool counts comments and method entries before moving a threshold. |
| SonarQube | Pick a function flagged for complexity and compare [the cost of each branch](../metrics/cognitive-complexity.md). | Keep existing coverage, security and quality gates in place during the trial. |
| CodeScene | Take three frequently edited files and compare their [hotspot ranks](../metrics/risk.md). | Record the history window, exclusions and how authors are grouped. |
| PHPStan | Follow a changed PHP type to its [dependent files and tests](related-tests.md). | Keep type checks in the existing job. |
| ESLint | Inspect a [TypeScript](../languages/typescript.md) change for a new [cycle](cycles.md). | Keep the existing lint rules and fixes. |

## Compare one revision

Run both tools on the same commit, with the same source directories and
exclusions. From the repository root, save an initial report.

```bash
ast-metrics analyze --report-html=report --report-json=metrics.json .
```

Check the production and test file counts first. If they differ, adjust
the paths or extensions before comparing scores. For example, a PHP
project using `.inc` files may need `--php-extensions=.inc`.

If two tools rank the same method differently, count its decisions by
hand with the [cyclomatic guide](../metrics/cyclomatic-complexity.md).
Keep a short note explaining any difference that affects your threshold.

## Introduce one check

For new work, try `ast-metrics review --base main` on a few branches.
The default review is advisory. If the findings help reviewers, choose
[a blocking severity](../getting-started/review-changes.md).

For a project-wide limit, run the following on a clean base branch
before starting new work. The ruleset command updates your configuration.

```bash
ast-metrics ruleset add complexity
ast-metrics lint
```

Review the configuration and existing violations. If you want to accept
those violations temporarily, run `ast-metrics baseline`. Inspect
`.ast-metrics-baseline.yaml` before committing it with the configuration.
Run `ast-metrics lint` again, then try a change that exceeds the limit
in a previously clean function. Check that it now fails.

See [rules and baselines](../ci/linting-architecture.md) for configuration
and [GitHub Actions](../ci/github-actions.md) for the pull request workflow.
