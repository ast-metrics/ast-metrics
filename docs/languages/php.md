---
description: "Explore Monolog with AST Metrics, analyze your PHP project and follow a dependency from PriceTest.php to Price.php."
---

# Static analysis for PHP

Six other components point to `Monolog/*` in 3.9.0. Follow one incoming link
before editing a shared logging contract. Then check whether its callers have
tests of their own.

[Compare Monolog releases](../gallery/monolog/change.html) ·
[Browse PHP projects](../gallery/index.md?language=PHP)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.php` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
For Drupal modules, include custom extensions with `ast-metrics analyze
--php-extensions=.inc,.module .`. With Composer, replace `ast-metrics` in both
commands with `php vendor/bin/ast-metrics`.

## Which tests depend on this file?

Replace `Price.php` with a path in your checkout.

```bash
ast-metrics impact --explain Price.php
```

In a small example, look for **`PriceTest.php` → `Price.php`**.

An imported class connects the files. Look for `use Shop\Price` and the call to
`new Price()` in the test. A class loaded by a string in a service container can
be harder to trace.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
