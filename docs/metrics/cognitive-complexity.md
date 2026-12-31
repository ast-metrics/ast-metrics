---
description: "Compare nested branches and guard clauses, then find the lines that contribute to a function's cognitive complexity."
---

# Cognitive complexity

**How much context do I have to remember while reading this function?**
Cognitive complexity starts at zero. A decision inside another decision
costs more because you have to keep the outer condition in mind.

## Same decisions, different nesting

```typescript
function canShip(order: Order) {
  if (order.paid) {                // +1
    if (order.inStock) {           // +2
      if (order.address) {         // +3
        return true;
      }
    }
  }
  return false;
}
```

The third condition only makes sense if the first two hold. The score is
**6**. Each early return below rules out one case before the next check.

```typescript
function canShip(order: Order) {
  if (!order.paid) return false;     // +1
  if (!order.inStock) return false;  // +1
  if (!order.address) return false;  // +1
  return true;
}
```

The score falls to **3**. Both versions have [cyclomatic complexity](cyclomatic-complexity.md)
**4** because they still make three decisions.

## Count the points

| Construct | Points |
|---|---|
| `if`, loop, `switch`, `match`, `catch`, ternary | 1 plus the current nesting depth |
| `else if`, `elif`, `else` | 1 each, with nesting inside the body |
| Case label, match arm, default | 0 |
| Consecutive identical boolean operators | 1 per run |
| Direct recursive call or jump to a label | 1 each |

For example, `a && b && c` adds one point. Switching operators in
`a && b || c` adds two in total. A nested function recognized as a separate
function gets its own score.

The analyzer counts methods scoring **above 15** as hard to follow. This
threshold is separate from the cyclomatic rules used in a review.

## Find the expensive lines

Run `ast-metrics review -o changes.html` and open a changed function's
score breakdown. Look for a line where nesting accounts for most of the
points. If the cost is spread across the function, try extracting one
well-defined step instead. For existing code, use
[`ast-metrics plan --explain`](../advanced-usage/changes.md).
