---
description: "Calculate Halstead volume, difficulty, effort, time and estimated bugs from operators and operands."
---

# Halstead metrics

**Why did the report change when the line count stayed the same?**
A short expression can contain many operations and names. Halstead metrics
count the operators (such as `+`) and operands (such as a variable or a
literal) that the parser finds in a function.

In `a + b + a`, the operator `+` occurs twice. The operands `a` and `b`
occur three times in total. Repetition adds to the length while the
vocabulary stays the same.

## From counts to estimates

Imagine a function with two distinct operators used six times in total
and six distinct operands used twelve times. Use lowercase `n` for
distinct counts and uppercase `N` for all occurrences. Subscript 1 means
operators and 2 means operands.

| Measure | Calculation | Example |
|---|---|---|
| Vocabulary | n₁ + n₂ | 8 |
| Length | N₁ + N₂ | 18 |
| Estimated length | n₁ × log₂(n₁) + n₂ × log₂(n₂) | 17.51 |
| Volume | length × log₂(vocabulary) | 54 |
| Difficulty | (n₁ / 2) × (N₂ / n₂) | 2 |
| Effort | difficulty × volume | 108 |
| Estimated time | effort / 18 | 6 seconds |
| Estimated delivered bugs | volume / 3000 | 0.018 |

The logarithm uses base two. In this example, 2³ = 8, so the volume is
18 × 3. That volume also feeds the [maintainability index](maintainability-index.md).

## Read the report

A class averages its methods' measurements. A file with classes averages
the measured classes and top-level functions. Two methods with volumes
40 and 68 give their class a volume of 54.

Under **Bug probability (Halstead)**, the terminal shows the sum of the
class estimates alongside the average and maximum per class. A value of
0.018 is a model estimate, **not a 1.8% chance of failure**. Use changes
in volume to decide where to read more closely. The time estimate uses a
fixed rate and cannot tell you how long a developer spent on the code.
