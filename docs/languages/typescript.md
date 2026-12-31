---
description: "Explore Zod with AST Metrics, analyze your TypeScript project and follow a dependency from price.test.ts to price.ts."
---

# Static analysis for TypeScript

Zod’s map grows from 14 to 16 components between v3.23.8 and v3.24.1. Open the
comparison and look for the new links. Check which of them reach the existing
error type in `deno/lib/ZodError.ts`.

[Compare Zod releases](../gallery/zod/change.html) ·
[Browse TypeScript projects](../gallery/index.md?language=TypeScript)

## Analyze your repository

Start at the repository root. AST Metrics looks for `.ts` files.

```bash
ast-metrics analyze --report-html=report .
```

Open `report/index.html` and inspect the Architecture page.
If the project also uses TSX, try `ast-metrics analyze
--typescript-extensions=.tsx .` and check for parse errors. To run through npm,
prefix the commands with `npx`.

## Which tests depend on this file?

Replace `price.ts` with a path in your checkout.

```bash
ast-metrics impact --explain price.ts
```

In a small example, look for **`price.test.ts` → `price.ts`**.

A relative import such as `import { price } from './price'` reaches `price.ts`
without spelling out its extension. Compare the suggested file with the tests that
import the same function through a barrel.

[Check indirect dependencies and run the relevant tests](../recipes/related-tests.md).
