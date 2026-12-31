---
description: "Cyclomatic complexity counts the independent paths through your code: what it means, thresholds, and how to reduce it."
---

# Cyclomatic Complexity

**How many independent paths does a function have?** Count the decisions
to find functions that deserve closer testing. Compare individual functions
first. A large class can have a high total spread across many simple methods.

## Count it yourself, once

A function starts at 1 (the straight road with no decisions). Then each
`if`, `elseif`, loop, `case`, `catch`, `&&` and `||` adds one:

```typescript
function shippingCost(order: Order): number {  // 1: the function itself
  if (order.isDigital) {                       // +1 → 2
    return 0;
  }
  let cost = 5;
  for (const item of order.items) {            // +1 → 3
    if (item.fragile && item.weight > 10) {    // +2 → 5 (the if, the &&)
      cost += 12;
    }
  }
  return cost;
}
```

The result is **5**. One test can exercise several decisions, so the score
doesn't prescribe a minimum number of tests. Here, try a digital order,
an empty order and a mix of fragile and ordinary items around the weight limit.

An `else`, a `switch` header and a `default` add zero. Each non-default
case adds one. A nested function gets its own score. A class or file total
includes the functions it contains and any decisions at the enclosing level.

![Low, high and critical complexity, seen as mazes](../images/ill-ccn.webp)

## When to investigate

[Review](../getting-started/review-changes.md) starts flagging new or
worsened functions at 10. A new function at 25 or above is a high-severity
finding. Check the maximum alongside the average to catch outliers.

## What guard clauses change

Both functions below score **4**. Early returns let you read the second
version with less context in mind. Its [cognitive complexity](cognitive-complexity.md)
falls from 6 to 3.

=== "Before: three levels of nesting"

    ```typescript
    function pay(o: Order) {
      if (o != null) {
        if (o.isPaid == false) {
          if (o.total > 0) {
            charge(o);
          }
        }
      }
    }
    ```

=== "After: guard clauses"

    ```typescript
    function pay(o: Order) {
      if (o == null) return;
      if (o.isPaid) return;
      if (o.total <= 0) return;

      charge(o);
    }
    ```

To reduce the number of decisions, look for duplicate conditions or cases
that can share a rule. Extracting a helper can make a function easier to
follow while adding another function entry to the file total.

## See it on your code

```bash
ast-metrics analyze .
```

The `Complexity` block of the summary gives the totals, averages and maximums.
In the HTML report, the code map colors every bubble by complexity, and the
Classes page sorts by it. To set a ceiling, run the following command.

```bash
ast-metrics ruleset add complexity
```

This adds a `max_cyclomatic` rule to your
[`.ast-metrics.yaml`](../ci/linting-architecture.md). Use a baseline to
track existing violations separately.
