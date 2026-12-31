---
description: "Explore Mockito with AST Metrics, analyze your Java project and follow a dependency from shop/PriceTest.java to shop/Price.java."
---

# Static analysis for Java

Mockito’s map grows from 35 components to 36. The most connected package also
moves under `mockito-core/`. Before interpreting the extra links as coupling,
check which paths changed with the move.

[Compare Mockito releases](../gallery/mockito/change.html) ·
[Browse Java projects](../gallery/index.md?language=Java)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.java` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
Run at the repository root to include both `src/main/java` and `src/test/java`. A
mock can record a call without exercising its real implementation.

## Which tests depend on this file?

Replace `shop/Price.java` with a path in your checkout.

```bash
ast-metrics impact --explain shop/Price.java
```

In a small example, look for **`shop/PriceTest.java` → `shop/Price.java`**.

A reference to `new Price()` can link two classes in the same package without an
explicit import. Check the package declarations if two modules define a type with
the same short name.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
