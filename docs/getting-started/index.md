---
description: "Why AST Metrics: abstract syntax trees and component graphs reveal complexity, coupling and risk beyond simple linting."
---

# Why AST Metrics?

!!! info "TL;DR"
    [Generate a report and find your first improvement →](first-execution.md)

AST Metrics goes beyond simple linting. It uses **Abstract Syntax Trees (AST)** and **Component Graphs** to analyze your code from a mathematical perspective.

## From Code to Insights

By analyzing the relationships between every file, class, and function, AST Metrics extracts the **general architecture** of your project. It allows you to step back and see the big picture.

It helps you answer critical questions:

- **Architecture**: Is my code structured as I expect? Are there hidden dependencies?
- **Risk**: Which complex files change frequently?
- **Coupling**: How entangled are my components?

## How it works

1.  **Parse**: It reads your source code and builds an AST for each file.
2.  **Graph**: It connects all components (classes, functions) to build a dependency graph.
3.  **Analyze**: It applies graph theory and mathematical models to find patterns, clusters, and anomalies.

![The AST Metrics HTML report, opening with a plain-language verdict](../images/report-overview.png)

??? tip "Also available as a CLI tool"
    AST Metrics can also be used directly in your terminal for quick analysis or CI/CD pipelines: `ast-metrics analyze` prints a detailed summary. Try `ast-metrics analyze --brief .` for three places to start.

## Key Benefits

- **Language-agnostic**: compare multiple languages in one report.
- **Standalone**: No complex setup, databases, or servers required. Just a single binary.
- **Fast**: Written in Go for high performance on large codebases.

## Supported languages

AST Metrics analyzes **Go, PHP, Python, TypeScript, Rust, Java, C#, C++
and Ruby**. Support for **Rattle** (`.rt`) is experimental. The parsers
share a counting model, while dependency resolution varies by language.

Files are picked up by extension. If your project uses unusual ones, declare them
with the matching flag (`--php-extensions=.inc,.module`, `--go-extensions`, and so
on).

[Choose a language](../languages/index.md) to explore an example from the gallery and trace a test dependency.
