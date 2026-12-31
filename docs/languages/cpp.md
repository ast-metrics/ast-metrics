---
description: "Explore {fmt} with AST Metrics, analyze your C++ project and follow a dependency from price_test.cpp to price.hpp."
---

# Static analysis for C++

The fmt map shrinks from eight components in 10.2.1 to six in 11.1.4. Both maps
have two links. Inspect the header layout before interpreting the smaller count as
a simpler API.

[Compare {fmt} releases](../gallery/fmt/change.html) ·
[Browse C++ projects](../gallery/index.md?language=C%2B%2B)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.cpp`, `.cc`, `.cxx`, `.hpp`, `.hh`, `.hxx` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
The parser checks `.h` contents for C++ syntax because C shares the extension.
Include the headers directory and check macro-dependent behavior in your usual
build configurations.

## Which tests depend on this file?

Replace `price.hpp` with a path in your checkout.

```bash
ast-metrics impact --explain price.hpp
```

In a small example, look for **`price_test.cpp` → `price.hpp`**.

A local `#include "price.hpp"` links the test to the header. Check indirect
dependents as well. A change to an inline function can affect a source file that
includes the header through another header.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
