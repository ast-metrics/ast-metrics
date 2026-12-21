<p align="center" style="text-align:center">
<img alt="AST Metrics" src="https://raw.githubusercontent.com/ast-metrics/ast-metrics/main/docs/logo-ast-metrics-condensed.png" height="200px"/>
</p>

<p align="center" style="text-align:center">
<b>Code is written faster than it can be reviewed.</b>
<br />
AST Metrics reads your whole codebase (complexity, architecture, coupling, bus factor, test quality)
<br />
and, on every pull request, points at the few things that got worse.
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

<p align="center" style="text-align:center">
<a href="https://demo.ast-metrics.dev/"><img alt="ast-metrics analyze runs in the terminal, prints a summary with the hotspots, then the HTML report opens: a plain-language verdict, the architecture in layers, the dependency graph" src="docs/demo.gif" width="860" /></a>
<br />
<i>One command, two seconds, then the report. <a href="https://demo.ast-metrics.dev/">Explore this one live</a>, or <a href="https://analyze.ast-metrics.dev">run it on any public repository</a> without installing anything.</i>
</p>

<p align="center" style="text-align:center">
<b>No server. No account. One binary.</b> Same code, same verdict. Nothing leaves your machine.
<br />
<b>20,000+ lines of code analyzed per second</b>, on a laptop.
</p>

<p align="center" style="text-align:center">
<a href="https://github.com/ast-metrics/ast-metrics/actions/workflows/test.yml"><img src="https://github.com/ast-metrics/ast-metrics/actions/workflows/test.yml/badge.svg" alt="CI"></a>
<img src="https://img.shields.io/github/v/release/ast-metrics/ast-metrics" alt="GitHub Release">
<a href="https://opensource.org/licenses/MIT"><img src="https://img.shields.io/badge/License-MIT-yellow.svg" alt="License: MIT"></a>
<a href="https://github.com/sponsors/Halleck45"><img src="https://img.shields.io/static/v1?label=Sponsor&amp;message=%E2%9D%A4&amp;logo=GitHub&amp;color=%23fe8e86" alt=""></a>
<img src="https://img.shields.io/github/downloads/ast-metrics/ast-metrics/total" alt="GitHub all releases">
<a href="https://goreportcard.com/report/github.com/ast-metrics/ast-metrics"><img src="https://goreportcard.com/badge/github.com/ast-metrics/ast-metrics" alt="Go Report Card"></a>
<a href="https://pkg.go.dev/github.com/ast-metrics/ast-metrics"><img src="https://pkg.go.dev/badge/github.com/ast-metrics/ast-metrics.svg" alt="Go Reference"></a>
<a href="https://github.com/avelino/awesome-go"><img src="https://awesome.re/mentioned-badge-flat.svg" alt="Mentioned in Awesome Go"></a>
</p>

<p align="center" style="text-align:center">
<a href="https://ast-metrics.dev/">Documentation</a> | <a href=".github/CONTRIBUTING.md">Contributing</a>
</p>

<br />

## Getting Started

Install with Homebrew (macOS, Linux):

```console
brew install ast-metrics/tap/ast-metrics
```

or with the install script (any platform, downloads an `./ast-metrics` binary in the current directory):

```console
curl -fsSL https://install.ast-metrics.dev | sh
```

Then analyze your project:

```console
ast-metrics analyze /path/to/your/code
```

You get a summary right in your terminal: maintainability, estimated bug probability, coupling, and the hotspots worth refactoring first. Add `--report-html=<dir>` when you want a full report, or `--tui` to explore the results in a full-screen dashboard. Nothing is written to disk unless you ask for it.

### Report language

Human-readable reports (terminal summary, Markdown and HTML) are rendered in English by default. Select Simplified Chinese with `--lang zh-CN` (or its alias `--language zh-CN`).

English (default):

```console
ast-metrics analyze /path/to/your/code
```

Simplified Chinese中文:

```console
ast-metrics analyze /path/to/your/code --lang zh-CN
```

Generate reports and run the other human-readable commands in Chinese:

指定` --lang zh-CN`输出中文报告：

```console
# Terminal summary + HTML report
ast-metrics analyze . --lang zh-CN --report-html=./build/report-html

# Terminal summary + Markdown, JSON, SARIF and OpenMetrics reports
ast-metrics analyze . --lang zh-CN --report-markdown=./build/report.md --report-json=./build/report.json --report-sarif=./build/report.sarif --report-openmetrics=./build/report.prom

# Pull request review, lint and CI
ast-metrics review --lang zh-CN
ast-metrics lint --lang zh-CN
ast-metrics ci --lang zh-CN
```

You can also set the language in `.ast-metrics.yaml` instead of passing the flag every time:

配置文件`.ast-metrics.yaml` 中配置：

```yaml
language: zh-CN
```

The command-line flag takes precedence over the configuration file. Machine-readable identifiers and field names (JSON, OpenMetrics, SARIF rule ids) stay unchanged.

> Docker image, npm, pip, Composer, `.deb`/`.rpm` packages and manual downloads: see the [installation instructions](https://ast-metrics.dev/getting-started/install/).

## Review a pull request, without the noise

```console
ast-metrics review
```

It compares your branch with its base and reports only new or worsened findings: a new overly complex function, a coupling regression, a class that lost maintainability. Legacy code stays quiet. Unlike AI code reviewers, it is deterministic and free: same code, same verdict, no per-seat pricing. Add `--fail-on=high` when you want it to block the merge.

➡️ [Reviewing your changes](https://ast-metrics.dev/getting-started/review-changes/)

## What you get

| | |
|---|---|
| **PR review** | `ast-metrics review` flags only what got worse against the base branch |
| **Architectural analysis** | Coupling, instability, community detection: catch design drift early |
| **Code metrics** | Cyclomatic complexity, maintainability index, lines of code |
| **Activity metrics** | Commit history and bus factor: know who owns what |
| **Linter** | Enforce thresholds on complexity, coupling, volume and architecture |
| **CI/CD ready** | GitHub Actions, GitLab CI, any pipeline; exits non-zero on violations |
| **Report formats** | HTML dashboard, JSON, Markdown, SARIF, OpenMetrics |
| **MCP server** | Give AI coding agents architectural awareness |

<p align="center" style="text-align:center">
<a href="https://analyze.ast-metrics.dev/ast-metrics/ast-metrics"><img alt="The interactive dependency graph: hubs, natural communities and circular dependencies at a glance" src="https://raw.githubusercontent.com/ast-metrics/ast-metrics/main/docs/report-dependencies.png" /></a>
<br />
<i>The dependency graph: hubs, natural communities and circular dependencies at a glance.</i>
</p>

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

## Give your AI agent architectural awareness

AI coding agents read code linearly. Running as an [MCP server](https://modelcontextprotocol.io/), AST Metrics gives Claude Code, Cursor or Copilot on-demand access to complexity, coupling, dependencies and risk, so you can ask things like *"What are the riskiest files to refactor?"* or *"What would break if I change the UserService class?"*.

```bash
ast-metrics mcp .
```

An agent writes faster than anyone reviews, and a cycle between two modules takes one import. After a change, one command says what it did to the architecture, in about a second:

```bash
ast-metrics architecture --since HEAD --strict
```

It names the import that closes a cycle and the way back, and the lines the change wrote that already exist elsewhere, with the file and line to reuse instead. It fails when the change made the architecture worse, so it works as a hook. The same check is the MCP tool `check_architecture_change`.

➡️ [MCP server setup and tools](https://ast-metrics.dev/ai/mcp-server/)

## Supported languages

Go, PHP, Python, Rust, Java, C#, TypeScript, C++ and Ruby.

The same model scores every language: an `if` costs the same in Go as in Ruby,
and a line of code is counted the same way in PHP as in C++. Compare a Python
service with its Rust rewrite and the numbers mean the same thing.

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

Discussions, bug reports and pull requests are welcome: [start here](.github/CONTRIBUTING.md). AST Metrics is open-source software [licensed under the MIT license](LICENSE).

## Support the project

AST Metrics is built and maintained on free time. If it saved you some of yours:

- ⭐ **Star the repository**. It costs nothing and it is how most developers discover the tool.
- ❤️ **[Become a sponsor](https://github.com/sponsors/Halleck45)**. Sponsorship directly funds maintenance time and the addition of new languages and metrics.
