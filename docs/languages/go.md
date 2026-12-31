---
description: "Explore Gin with AST Metrics, analyze your Go project and follow a dependency from price_test.go to price.go."
---

# Static analysis for Go

Three components point to `internal/bytesconv` in Gin v1.10.0. Choose one
importer. Before changing the conversion helper, check which other packages rely
on that behavior.

[Compare Gin releases](../gallery/gin/change.html) ·
[Browse Go projects](../gallery/index.md?language=Go)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.go` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
Run from the module root so the resolver can read `go.mod`. For a side-effect
import, the explanation may identify the package while leaving the exact file
uncertain.

## Which tests depend on this file?

Replace `price.go` with a path in your checkout.

```bash
ast-metrics impact --explain price.go
```

In a small example, look for **`price_test.go` → `price.go`**.

A test calling `Price()` in the same package can reach the function without an
import. A helper can add another step. Try `--max-depth 1` to see which tests
depend on it directly.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
