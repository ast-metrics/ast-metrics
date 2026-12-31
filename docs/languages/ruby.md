---
description: "Explore Jekyll with AST Metrics, analyze your Ruby project and follow a dependency from spec/price_spec.rb to lib/price.rb."
---

# Static analysis for Ruby

In Jekyll, the number of components pointing to `lib/jekyll/liquid_renderer` rises
from nine to ten while the total number of links stays at 23. Compare the two
releases to find what moved.

[Compare Jekyll releases](../gallery/jekyll/change.html) ·
[Browse Ruby projects](../gallery/index.md?language=Ruby)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.rb` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
Analyze the repository root to include `lib/` and `spec/`. Review dynamically
defined methods separately when interpreting a [cohesion
score](../metrics/lcom4.md).

## Which tests depend on this file?

Replace `lib/price.rb` with a path in your checkout.

```bash
ast-metrics impact --explain lib/price.rb
```

In a small example, look for **`spec/price_spec.rb` → `lib/price.rb`**.

An RSpec file can load the class with `require_relative '../lib/price'`. When the
application autoloads constants, also search for specs that mention the constant
without an explicit require.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
