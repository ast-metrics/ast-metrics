# Review: syntax errors, cache and diagnostics

Use `--max-findings 0` to list every regression. The JSON report also contains the improvements.

## When a file cannot be parsed

The parser can stumble on a real syntax error, or on valid code its grammar does not know yet. `review` tells the cases apart by looking at the base.

| The file | What happens |
|---|---|
| parsed before the change, and no longer does | listed, not compared, and any `--fail-on` level exits non-zero once the reports are written |
| is new | listed, and judged on what could be read |
| already had the error | compared as usual |

A listed file appears under `parseErrors` in the JSON report, where `gate` becomes `incomplete` unless another finding already fails it. The default, `--fail-on never`, stays advisory.

## The local cache

`review` keeps parsed files in `ast-metrics-review`, under the Git common directory (usually `.git`). Entries are keyed by content and parser build, and metrics are recomputed on every run. A missing or damaged entry is rebuilt.

The cache can hold identifiers and snippets of private or uncommitted code, so keep it local. Entries over a month old are dropped, and `ast-metrics clean` deletes them all. You can also set `AST_METRICS_REVIEW_CACHE=off` to do without it. The architecture graph has its own cache, which `AST_METRICS_ARCHITECTURE_CACHE=off` disables.

## Check your setup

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
