<p align="center">
  <img src="docs/logo-ast-metrics-large.png" width="220" alt="AST Metrics" />
</p>

<p align="center">
  <b>Static analysis for nine languages, from individual functions to system architecture.</b>
</p>

<p align="center" style="text-align:center">
<img src="docs/languages/go.png" width="36" height="36" alt="Go" title="Go" />
<img src="docs/languages/php.png" width="36" height="36" alt="PHP" title="PHP" />
<img src="docs/languages/python.png" width="36" height="36" alt="Python" title="Python" />
<img src="docs/languages/rust.png" width="36" height="36" alt="Rust" title="Rust" />
<img src="docs/languages/java.png" width="36" height="36" alt="Java" title="Java" />
<img src="docs/languages/csharp.png" width="36" height="36" alt="C#" title="C#" />
<img src="docs/languages/typescript.png" width="36" height="36" alt="TypeScript" title="TypeScript" />
<img src="docs/languages/cpp.png" width="36" height="36" alt="C++" title="C++" />
<img src="docs/languages/ruby.png" width="36" height="36" alt="Ruby" title="Ruby" />
</p>

<p align="center">
  <a href="https://demo.ast-metrics.dev/">Explore the live report</a> ·
  <a href="#getting-started">Install</a> ·
  <a href="https://ast-metrics.dev/">Documentation</a> ·
  <a href=".github/CONTRIBUTING.md">Contributing</a>
</p>

AST Metrics parses your code, maps dependencies and brings in Git history to show how the system evolved. Follow a dependency across modules, see which functions make a file hard to read, and check how often that file changes.

[![AST Metrics analyzing a project in the terminal and opening the interactive HTML report](docs/demo.gif)](https://demo.ast-metrics.dev/)

## Getting Started

Install with Homebrew on macOS or Linux, or [choose another installation method](https://ast-metrics.dev/getting-started/install/).

```sh
brew install ast-metrics/tap/ast-metrics
```

From the root of your project, run

```sh
ast-metrics analyze --report-html=report .
```

Open `report/index.html` in your browser. The analysis runs locally and the report works offline. For a terminal summary, run `ast-metrics analyze --brief .` or use `--tui` for the interactive dashboard.

## Explore the codebase

| What you want to understand | Where to look |
|---|---|
| Which parts of the system depend on each other? | Follow imports between components, inspect layers and cycles, and see which modules form communities in the dependency graph. |
| Why is a function difficult to follow? | Compare cyclomatic complexity, which measures independent paths, with cognitive complexity, which gives extra weight to nested decisions. |
| Where would a refactoring pay off? | Look for complex code that changes frequently and has many dependents. Check the linked tests before editing. |
| Which files tend to change together? | Inspect Git history for files edited in the same commits, including pairs with no direct import between them. |
| Where is knowledge concentrated? | Compare contributor activity and bus factor across components. |

![Dependency graph showing hubs, communities and cycles](docs/report-dependencies.png)

### Trace a dependency

```sh
ast-metrics arch -o architecture.html
```

Choose two components in the [architecture explorer](docs/architecture-explorer.md). It finds a shortest path between them and shows the file imports behind each step. Swap the endpoints to check whether there is a path back.

### See how the architecture evolved

```sh
ast-metrics analyze --history --report-html=report .
```

With a year of Git history available, you can follow components as they split or merge and trace a dependency that cuts across layers back to the commit that introduced it.

### Plan a change

```sh
ast-metrics plan
ast-metrics impact src/store.go
```

`plan` ranks up to three refactoring candidates by default and explains the ranking. Give `impact` a file in your project to see dependent files and suggested tests. [How plan and impact work](docs/impact.md)

## Review a pull request

From a feature branch, compare your changes with a local `main` branch.

```sh
ast-metrics review --base main -o review.html
```

Open `review.html` in your browser. The report works offline. Check for private paths and commit references before sharing it.

Run `ast-metrics review` for terminal output. Use `--base HEAD` to review uncommitted changes or `--fail-on=high` to block a merge on high-severity findings.

[Review guide](https://ast-metrics.dev/getting-started/review-changes/) · [Syntax errors and the local cache](docs/review.md)

<details>
<summary>Example · A new dependency cycle and a rise in complexity</summary>

In the [sample shop](scripts/demo-review.py), checkout already depends on payments through orders. This import in `payments/pay.ts` closes the loop.

```diff
+ import { checkout } from '../checkout/submit';
```

[Trace the cycle](https://ast-metrics.dev/review.html#change-0) through `payments → checkout → orders → payments`.

In the same change, three nested conditions raised the cognitive complexity of `shippingFee` from **1 to 7**. The first adds one point, the second adds two and the third adds three. [See the score for each line](https://ast-metrics.dev/review.html#complexity-4-cognitive).

The payment limit also went from 10 to 11. The test file still expects 10. [See why AST Metrics suggested checking it](https://ast-metrics.dev/review.html#watch-0-0) based on the last ten commits that changed the payment code.

</details>

## Lint your architecture

```bash
ast-metrics init                      # create a .ast-metrics.yaml config file
ast-metrics ruleset add architecture  # pick rulesets (volume, complexity...)
ast-metrics lint
```

Thresholds live in your YAML config: maximum complexity, coupling limits, forbidden dependencies between components, size limits per method... Legacy codebase with hundreds of violations? Run `ast-metrics baseline` once: it snapshots today's violations, and `lint` only fails on new ones.

➡️ [Rulesets, thresholds and baseline](https://ast-metrics.dev/ci/linting-architecture/)

## Run it in CI

`ast-metrics ci` runs the linter, generates every report (HTML, JSON, Markdown, SARIF, OpenMetrics) and exits non-zero when violations are found. On GitHub, a single step is enough:

```yaml
- uses: ast-metrics/action-ast-metrics@v2
```

On each pull request, the action runs `ast-metrics review` and comments with only the new or worsened findings.

➡️ [CI/CD guides: GitHub Actions, GitLab CI](https://ast-metrics.dev/ci/github-actions/)

## Use AST Metrics from a coding agent

Start the [MCP server](https://modelcontextprotocol.io/) to let your agent query the project.

```bash
ast-metrics mcp .
```

Before an edit, `get_change_impact` tells the agent which files and tests depend on the one it is about to touch.

After editing, call `check_architecture_change` to look for new cycles and repeated code. To run the same check in a Git hook, use

```bash
ast-metrics architecture --since HEAD --strict
```

➡️ [MCP server setup and tools](https://ast-metrics.dev/ai/mcp-server/)

## Supported languages

Go, PHP, Python, Rust, Java, C#, TypeScript, C++ and Ruby.

The [language matrix](docs/language-conformance.md) documents how each parser handles complexity, logical lines, dependency resolution and test discovery. It includes examples and known limitations.

<details>
<summary>How C++ is read</summary>

C++ is read from its syntax alone, without a preprocessor or the build. A `.h`
file is analyzed when its content looks like C++, so plain C headers are left
alone. Both branches of an `#ifdef` are counted, code wrapped in a macro the
parser cannot expand is only partly understood, and a lambda's complexity goes
to the function that holds it. An `#include` is found from the including file,
then from the project's own directories, never from the compiler's include
paths.

</details>

## Contributing

<p align="center" style="text-align:center">
<a href="https://github.com/ast-metrics/ast-metrics/actions/workflows/test.yml"><img src="https://github.com/ast-metrics/ast-metrics/actions/workflows/test.yml/badge.svg" alt="CI"></a>
<img src="https://img.shields.io/github/v/release/ast-metrics/ast-metrics" alt="GitHub Release">
<a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="License: MIT"></a>
<a href="https://github.com/sponsors/Halleck45"><img src="https://img.shields.io/static/v1?label=Sponsor&amp;message=%E2%9D%A4&amp;logo=GitHub&amp;color=%23fe8e86" alt=""></a>
<img src="https://img.shields.io/github/downloads/ast-metrics/ast-metrics/total" alt="GitHub all releases">
<a href="https://goreportcard.com/report/github.com/ast-metrics/ast-metrics"><img src="https://goreportcard.com/badge/github.com/ast-metrics/ast-metrics" alt="Go Report Card"></a>
<a href="https://pkg.go.dev/github.com/ast-metrics/ast-metrics"><img src="https://pkg.go.dev/badge/github.com/ast-metrics/ast-metrics.svg" alt="Go Reference"></a>
<a href="https://github.com/avelino/awesome-go"><img src="https://awesome.re/mentioned-badge-flat.svg" alt="Mentioned in Awesome Go"></a></p>

Discussions, bug reports and pull requests are welcome: [start here](.github/CONTRIBUTING.md). AST Metrics is open-source software [licensed under the MIT license](LICENSE).

## Support the project

AST Metrics is built and maintained on free time. If it saved you some of yours:

- ⭐ **Star the repository**. It costs nothing and it is how most developers discover the tool.
- ❤️ **[Become a sponsor](https://github.com/sponsors/Halleck45)**. Sponsorship directly funds maintenance time and the addition of new languages and metrics.
