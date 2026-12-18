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

Run an analysis to see the file count, elapsed time and up to three suggestions based on architecture, hotspots and tests. Add `--detailed` for the full metrics table.

```console
ast-metrics analyze /path/to/your/code
```

You get a summary right in your terminal: maintainability, Halstead estimates, coupling, and the hotspots worth refactoring first. Add `--report-html=<dir>` when you want a full report, or `--tui` to explore the results in a full-screen dashboard. Nothing is written to disk unless you ask for it.

> Docker image, npm, pip, Composer, `.deb`/`.rpm` packages and manual downloads: see the [installation instructions](https://ast-metrics.dev/getting-started/install/).

Halstead’s theoretical defect estimate is volume divided by 3,000. It does not predict the probability of a bug. Test traceability counts production structures (classes and top-level functions) linked to test files by static analysis. Tests are never executed. JSON reports expose these counts under `testTraceability` when test files and production structures are available.

## Review a pull request, without the noise

```console
ast-metrics review
ast-metrics review --base HEAD
ast-metrics review --base main --max-findings 3 src/
```

Review shows new or worsened issues first, with the file, line when available,
and a suggested fix when possible. Use `--base HEAD` for uncommitted changes
or `--base main` to include work on your branch. Use `--max-findings 0` to
see every regression. The full JSON report also includes all improvements.

If a parser reports a syntax error in a new or modified file, review lists the affected paths and skips their file metrics. This check covers all nine languages. A newer language feature can also trigger a parser error. JSON reports include `parseErrors` and set `gate` to `incomplete` unless another finding already fails the gate. The default `--fail-on=never` keeps the review advisory. With `high`, `medium` or `any`, an incomplete review exits non-zero after writing the reports. Unchanged files stay quiet.

➡️ [Reviewing your changes](https://ast-metrics.dev/getting-started/review-changes/)

### Local review cache

`review` reuses parsed files across the working tree, its base and subsequent runs. It checks file contents each time and recomputes metrics, dependencies and rules. Cache entries are specific to the parser build. Missing or damaged entries are rebuilt automatically.

The cache lives in `ast-metrics-review` under the Git common directory (usually `.git`). It can contain identifiers and snippets from private or uncommitted code. Keep it local and delete that directory to reclaim space. Set `AST_METRICS_REVIEW_CACHE=off` to skip reading and writing this cache. The architecture graph has its own cache, controlled by `AST_METRICS_ARCHITECTURE_CACHE=off`.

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

## Choose where to refactor first

```bash
ast-metrics plan
ast-metrics plan --limit 5 -o plan.md
ast-metrics plan --format json
```

The default shortlist includes up to three suggestions. Start with the highlighted branch or the import inside a cycle. Run `ast-metrics impact <file>` to find tests before editing.

Candidates have a function with cognitive complexity ≥ 5 or cyclomatic complexity ≥ 6, or an import inside a component cycle. Each cyclic group gets one suggestion. Scores favor complex code that changes frequently, has many importers, lacks visible direct test imports or relies heavily on one author. The report explains the weights. Import links can be package-wide in Go and cannot establish coverage. History uses non-merge commits from the last year when available. Effort is a relative estimate, independent of the priority score.

## Trace the impact of a change

See the [language examples and limits](docs/impact-languages.md) for how tests are selected.

```sh
ast-metrics impact src/store.go
ast-metrics impact
ast-metrics impact --base origin/main --format json
```

Pass one or more files relative to `--root` (default `.`) to inspect the current
source graph. Without arguments, `impact` checks the whole Git working tree
against HEAD, including staged changes and untracked files that Git does not
ignore. Use `--base` to include changes since the common ancestor with a branch.

Use `--explain` to see one shortest dependency path per result, such as
`api/show_test.go → api/show.go → store/get.go`. Paths marked
`(dependency found before the change)` explain dependencies that existed before a change, including
deletions. Changed files are excluded from the dependent lists. Suggested tests
come from static dependencies. Dynamic calls can be missed and no tests are run.

When the Go resolver keeps a whole imported package because it cannot
identify the exact file, `impact` marks the match as possible. Use `--explain`
to see which step is uncertain. JSON lists those steps under `packageImports`
on the affected paths. Among equally short paths in the same revision,
`impact` prefers the one with fewer such steps. All paths are static estimates.

For Go, look under **Changes to exported Go declarations** to see which
functions, methods on exported types and named interfaces were added, changed
or removed. Removed declarations point to the old file and line. Pass an
explicit file to list its current declarations. For example, run
`ast-metrics impact store/reader.go` before editing, then `ast-metrics impact`
after editing. Use `--tests-only` to skip this check.

The comparison uses declaration syntax. It ignores function bodies, parameter
names, comments and moves within a package. It does not resolve type aliases,
check compatibility, follow embedded interfaces or evaluate build tags.
Structs, variables, constants and test files are outside this check. JSON
includes `goExports` when there are results and `goExportsSkipped` for directories
where a source could not be read or parsed, or a declaration was ambiguous.

For TypeScript and TSX, `impact` lists exported interfaces, type aliases,
functions and variables initialized with arrow functions or function expressions.
It groups overloads, follows local export aliases and labels the default export
`default`. Moving a declaration to another module changes its import path.
Test files are excluded. JSON uses `typeScriptExports` and lists unreadable or
invalid files under `typeScriptExportsSkipped`.

This syntax check skips classes and re-exports from other modules. It ignores
function bodies, so a change to an inferred return type can go unnoticed.
Use the TypeScript compiler to check compatibility.

Use `--tests-only` for a focused list of suggested tests. From a Go module root,
`impact` also suggests a `go test` command for up to six affected packages
within that module. The command includes packages beyond the display limit.

Tests with shorter dependency paths come first. Among direct matches with
the same number of uncertain imports, `impact` puts a nearby test with the
same name first, such as `cart_test.go` for `cart.go` or `cart.spec.ts` for
`cart.ts`. This only ranks tests already found through dependencies.

Use `--max-depth 1` for direct dependencies only. Text shows up to ten entries
per section by default. Use `--limit 0` for all entries or `--format json` for
all paths within the requested depth and a list of skipped files.

## Share an architecture map

```sh
ast-metrics arch --output architecture.svg
ast-metrics arch --output architecture.mmd
ast-metrics arch --output architecture.html
```

Use the SVG in a README with `![Dependency map](architecture.svg)`. Paste
the contents of the `.mmd` file into a Mermaid code block, or open the HTML
file offline to explore the project. Arrows point from a component to the
one it uses. The static maps group components and skip Git history.

The file extension selects the format. Use `--format svg` or
`--format mermaid` to write the diagram to standard output. The current
map uses the working tree. For a comparison, use
`ast-metrics arch --since main --output changes.json`.

### Try an interactive review in a sandbox

From this checkout, create a small TypeScript and Python shop with ten Git
edits and one pending change. The demo uses a new local directory. It does
not need a GitHub account or network access once the CLI is built.

```bash
go build -o ./ast-metrics ./cmd/ast-metrics
python3 scripts/demo-review.py ./ast-metrics ../ast-metrics-demo
```

Open the printed URL. Select **New cycle** and follow **Review hints** beside
`payments/pay.ts`. Check why the untouched payment test is suggested in eight
of ten edits. In **Complexity**, expand `shippingFee` to see which nested
condition adds three points. Use the generated `shop` directory to inspect
the commits or edit the files and run the comparison again.

### Compare two commits

```bash
ast-metrics arch --since main --to HEAD -o changes.html
ast-metrics arch --since v1 --to v2 --format json
```

These comparisons use the exact endpoints, excluding local edits and untracked files. Use `--since main` alone to include the working tree.

To locate the commit that added or removed each link, use `ast-metrics arch --since HEAD~5 --to HEAD --trace -o changes.html`. This replays each first-parent commit and can take time on large ranges. Merges are attributed to the merge commit. The last matching link transition may predate the completion of a cycle. When component boundaries change, some links may have no match.

### Show the architecture change in a pull request

```bash
ast-metrics arch --since main -o changes.md
ast-metrics arch --since main -o changes.html
```

Paste the Markdown into your PR. It lists up to eight changes, with new cycles
first, the path back to the caller and example imports. Compare with the
working tree, including uncommitted edits. Use the actual base ref in CI.
With `--strict`, the file is written even when the architecture check fails.
The command does not post anything.

Open the HTML file offline to filter by component, file or change type.
Select a change to compare the same components before and after the edit.
A solid highlighted arrow marks an added import. A dashed one marks a removal.
**Save SVG** downloads the selected comparison as a standalone diagram.
Check component names and file paths before sharing it.
Use **Copy architecture summary** to copy the same Markdown as the CLI. A link to a
change works for anyone with access to the same report file.

### What got harder to follow?

Open **Complexity** in the HTML comparison. Switch between cognitive complexity
(nesting and control flow) and cyclomatic complexity (decision paths). Select
**Increased** or **Decreased** to review existing functions first. The chart
compares functions by file, class and name. New and removed functions are
listed separately. A rename or move may produce one of each. Ambiguous names
and unreadable or invalid files are reported separately. Use **Explain score**
to see the line numbers and points behind each total. **Link to this score**
restores the selected function and metric within the same HTML file.
**Copy explanation** copies a Markdown note for that function only.

### Which files usually change together?

Open **Review hints** in the HTML comparison. Select a changed file to see
untouched files often edited alongside it. Each percentage uses the selected
file’s history as its denominator. Select a commit to copy a local
`git show --stat` command. Nothing is run by the report. **Copy review hint** copies the selected pair,
its frequency and up to three recent example commits.

The report samples up to 300 non-merge commits with a parent, starting at
the base revision. It ignores whitespace-only edits and commits touching
more than 30 files. A pair must change together at least three times and
in at least half the changes to the selected file. Only analyzed paths
present on both sides qualify. Renames and shallow history can hide matches.
These hints never affect `--strict` or the PR summary. The HTML includes
repository paths and abbreviated commit IDs. Check them before sharing.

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

Before editing, ask the agent to call `get_change_impact` with `{"file":"src/store.go"}` to find dependent files and suggested tests. After editing, omit the file to inspect the current diff, or pass `{"base":"main","limit":5}`. Each section reports how many results were omitted. The tool reads the project and never runs tests.

An agent writes faster than anyone reviews, and a cycle between two modules takes one import. After a change, one command says what it did to the architecture, in about a second:

```bash
ast-metrics architecture --since HEAD --strict
```

It names the import that closes a cycle and the way back, and the lines the change wrote that already exist elsewhere, with the file and line to reuse instead. It fails when the change made the architecture worse, so it works as a hook. The same check is the MCP tool `check_architecture_change`.

➡️ [MCP server setup and tools](https://ast-metrics.dev/ai/mcp-server/)

## Check your setup and open a report

Run these commands from the project directory.

```sh
ast-metrics doctor
ast-metrics doctor --imports
ast-metrics analyze --report-html ast-metrics-html-report
ast-metrics open ast-metrics-html-report
```

`doctor` shows the Git revision and review base, configuration, source paths,
exclusions and HTML report location. It checks common coverage filenames
without reading coverage percentages. Use `--imports` to scan the repository
for imports without a local match. Third-party dependencies can appear here.

`open` uses the HTML directory in your settings or `ast-metrics-html-report`
by default. Pass another report directory or its `index.html` to open it.
Use `open --print` to get the full path without launching a browser.

## Supported languages

See the [language check matrix](docs/language-conformance.md) for examples,
known limits and commands to reproduce the checks locally.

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
