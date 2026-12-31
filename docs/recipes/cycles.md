---
description: "Locate the import that closes a dependency cycle, follow the return path and verify the fix."
---

# Break a dependency cycle

[Open the sample shop review](../review.html#change-0). Payments imports
checkout. Checkout already depends on orders, which imports payments.
The new import closes the loop.

```text
payments → checkout → orders → payments
```

## Find the new edge

```bash
ast-metrics arch --since main -o changes.html
```

Open the new cycle in `changes.html`. Follow the return path before
choosing an import to remove. For an existing cycle, use
`ast-metrics arch -o map.html` to inspect the whole repository.

## Decide who needs the information

Suppose payments imports checkout just to read a limit. Can checkout
pass the limit as an argument? That removes the dependency if payments
no longer needs anything else from checkout. If both sides need the same
type, consider a small shared module that imports neither of them.

## Check the fix

```bash
ast-metrics arch --since main --strict
```

A new cycle or a dependency against the layers can still make this check
fail. Read the remaining findings and [run the affected tests](related-tests.md).
To find which commit introduced a link, [trace the comparison](../advanced-usage/compare-versions.md).
