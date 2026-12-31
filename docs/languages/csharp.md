---
description: "Explore Dapper with AST Metrics, analyze your C# project and follow a dependency from PriceTests.cs to Price.cs."
---

# C# static analysis

Four of the five other components point to `Dapper/*` in 2.1.44. Pick an incoming
dependency. Would changing a public method affect the caller if its signature
stayed the same?

[Compare Dapper releases](../gallery/dapper/change.html) ·
[Browse C# projects](../gallery/index.md?language=C%23)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.cs` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
Include the application and test projects. When a class spans several partial
declarations, inspect each affected file before choosing tests.

## Which tests depend on this file?

Replace `Price.cs` with a path in your checkout.

```bash
ast-metrics impact --explain Price.cs
```

In a small example, look for **`PriceTests.cs` → `Price.cs`**.

A test with `using Shop;` and `new Price()` can link to the class in `namespace
Shop`. Where an interface is injected, check the registration separately to
identify the implementation used at runtime.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
