---
description: "Explore Django with AST Metrics, analyze your Python project and follow a dependency from test_price.py to price.py."
---

# Static analysis for Python

In Django 5.2, 15 other components depend on `django/conf`. Pick one and follow
its settings import. Does your proposed change affect the default value or only
one application’s override?

[Compare Django releases](../gallery/django/change.html) ·
[Browse Python projects](../gallery/index.md?language=Python)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.py` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
Include the tests directory when measuring [test
traceability](../metrics/test-quality.md). Python docstrings count toward [comment
lines](../metrics/volume.md).

## Which tests depend on this file?

Replace `price.py` with a path in your checkout.

```bash
ast-metrics impact --explain price.py
```

In a small example, look for **`test_price.py` → `price.py`**.

A named import such as `from price import price` gives the analyzer a path to the
function. If a framework loads the module by name, also check the integration
tests that enable it.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
