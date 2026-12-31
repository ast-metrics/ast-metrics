---
description: "Generate your first AST Metrics report, choose a function worth simplifying and find tests that depend on it."
---

# Quickstart

Find one function to simplify and the tests to run before editing it.
Start at the root of a Git checkout. For a first look without running anything, [open the demo](https://demo.ast-metrics.dev/).

## 1. Generate your report

Choose how to run AST Metrics. With Node.js installed, you can start with
`npx` even if your project uses another language.

=== "npx"

    ```bash
    npx ast-metrics analyze --report-html=report .
    ```

=== "Installed CLI"

    ```bash
    ast-metrics analyze --report-html=report .
    ```

=== "pipx"

    ```bash
    pipx run ast-metrics analyze --report-html=report .
    ```

=== "Composer"

    ```bash
    composer require --dev ast-metrics/ast-metrics
    php vendor/bin/ast-metrics analyze --report-html=report .
    ```

Open **`report/index.html`** in your browser. The report works offline.
For Homebrew, Docker or a standalone binary, see [installation](install.md).

## 2. Read three clues

Start on **Overview**. Your numbers will differ from this example.

<a class="quickstart-report" href="../../images/report-preview.png" aria-label="Open the full-size example report screenshot">
  <img src="../../images/report-preview.png" width="2400" height="1500" alt="Example overview showing a warning about tests, a test isolation score of 76 and one frequent contributor.">
  <span aria-hidden="true" style="top:26%">1</span>
  <span aria-hidden="true" style="top:56%">2</span>
  <span aria-hidden="true" style="top:65%">3</span>
</a>

1. **Read the summary.** Here it says some tests touch too much code.
2. **Check the number.** Test isolation is 76. Open [Test Quality](../metrics/test-quality.md)
   to learn how dependencies lower the score.
3. **Look at the team.** One person accounts for much of the recent activity.
   Consider pairing on the next change to a complex file.

Open **Architecture** and pick a module you recognize. Follow one incoming
arrow. Which other part of the project might need testing if you change it?
[Try this on a small map](../recipes/legacy.md).

## 3. Pick one improvement

=== "npx"

    ```bash
    npx ast-metrics plan
    ```

=== "Installed CLI"

    ```bash
    ast-metrics plan
    ```

=== "pipx"

    ```bash
    pipx run ast-metrics plan
    ```

=== "Composer"

    ```bash
    php vendor/bin/ast-metrics plan
    ```

Choose one suggestion and copy its file path **without the line number**.
For example, a run on AST Metrics itself pointed to
`internal/analyzer/volume/loc_visitor.go:17`. The suggested change was
to simplify a nested condition. If the plan is empty, choose a file
you expect to edit soon.

## 4. Find tests before editing

Replace the example path with yours. Keep the same runner you chose above.

=== "npx"

    ```bash
    npx ast-metrics impact --explain internal/analyzer/volume/loc_visitor.go
    ```

=== "Installed CLI"

    ```bash
    ast-metrics impact --explain internal/analyzer/volume/loc_visitor.go
    ```

=== "pipx"

    ```bash
    pipx run ast-metrics impact --explain internal/analyzer/volume/loc_visitor.go
    ```

=== "Composer"

    ```bash
    php vendor/bin/ast-metrics impact --explain internal/analyzer/volume/loc_visitor.go
    ```

Here are two paths from that run, shortened to filenames.

```text
loc_visitor_test.go → loc_visitor.go
aggregator_test.go → ast_analyzer.go → loc_visitor.go
```

Start with the direct test. The second path explains why a change to line
counting could also affect a project total. Run the tests with your usual
test runner. If nothing appears, [check for missing links](../recipes/related-tests.md).

[Browse all recipes →](../recipes/index.md){ .md-button .md-button--primary }

For a guided tour, [analyze Monolog](your-first-analysis.md).
To explore in the terminal, run `ast-metrics analyze --tui .` with the installed CLI.
