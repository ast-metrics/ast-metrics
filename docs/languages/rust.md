---
description: "Explore clap with AST Metrics, analyze your Rust project and follow a dependency from src/price_test.rs to src/price.rs."
---

# Static analysis for Rust

In clap v4.5.0, seven components point to `clap_builder/src/builder`. Follow one
link from outside the builder before deciding which crate’s tests to run.

[Compare clap releases](../gallery/clap/change.html) ·
[Browse Rust projects](../gallery/index.md?language=Rust)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.rs` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
Start from the directory containing `Cargo.toml`. When reading a function,
remember that the Rust `?` operator adds a possible exit path without adding a
cognitive point.

## Which tests depend on this file?

Replace `src/price.rs` with a path in your checkout.

```bash
ast-metrics impact --explain src/price.rs
```

In a small example, look for **`src/price_test.rs` → `src/price.rs`**.

A test module declared in `src/lib.rs` can reach the function through `use
crate::price::price;`. A production module containing inline tests can still
appear as production code. Inspect its `#[cfg(test)]` block too.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
