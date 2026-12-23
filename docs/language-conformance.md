# What the language checks cover

Use this table to see which examples the test suite checks. Each number counts
passing examples in one of the four linked suites below. A larger count can
reflect extra syntax or module layouts. It does not measure accuracy.

| Language | Cyclomatic complexity | Cognitive complexity | Logical lines | Dependencies | Method calls in the receiver example | Suggested test |
|---|---:|---:|---:|---:|---|---|
| Go | 10 | 24 | 11 | 3 | Named receiver | `price_test.go` |
| PHP | 11 | 26 | 12 | 1 | Own and foreign receivers distinguished | `PriceTest.php` |
| Python | 11 | 26 | 12 | 4 | Explicit `self` | `test_price.py` |
| TypeScript | 11 | 26 | 11 | 2 | Explicit `this` | `price.test.ts` |
| Java | 11 | 26 | 12 | 4 | Explicit `this` | `shop/PriceTest.java` |
| C# | 11 | 24 | 12 | 5 | Explicit `this` | `PriceTests.cs` |
| Rust | 10 | 24 | 11 | 13 | Explicit `self` | `src/price_test.rs` |
| C++ | 11 | 11 | 12 | 2 | Explicit `this->` | `price_test.cpp` |
| Ruby | 11 | 24 | 12 | 3 | Bare names, receiver lost | `spec/price_spec.rb` |

## How to interpret a result

- **Parsing.** The [recovery test](../internal/engine/conformance/recovery_test.go)
  writes a broken file in each language, then replaces it with valid examples.
  The parser must flag the broken version and clear the error after repair.
  Review marks a change incomplete when an added or modified file has a parse
  error. A blocking regression takes precedence. A grammar can reject valid
  syntax or recover without detecting every error. Check with the language's
  own tools before treating a parser warning as a compiler error.
- **Complexity.** The [cyclomatic](../internal/engine/conformance/cyclomatic_conformance_test.go)
  and [cognitive](../internal/engine/conformance/cognitive_conformance_test.go)
  suites check expected values for the same constructs across languages.
  A straight-line function scores 1 and 0 respectively. A single
  `if/else` scores 2 and 2. Constructs differ by language, including
  exception handling and ternary expressions.
- **Size and imports.** The [logical line](../internal/engine/conformance/volume_conformance_test.go)
  suite counts instructions. The [dependency](../internal/engine/conformance/dependency_conformance_test.go)
  suite checks which local files should be linked, including examples
  where similar names or external libraries must stay separate.
- **Calls.** The [receiver example](../internal/engine/conformance/method_calls_test.go)
  calls `reset` on both the current object and another instance. Python
  checks the conventional first parameter `self`. Rust checks a self parameter.
  Neither follows calls through fields or aliases. Ruby records both names
  without the receiver, so a call to another object can look like a local
  call in a cohesion score.
- **Tests.** The [impact examples](impact-languages.md) check a dependency
  path to a test file in each language. The tool does not run the tests.

## Reproduce the checks

From the repository root, run the deterministic checks and then a bounded
fuzzing session.

```sh
go test ./internal/engine/conformance -count=1 -v
go test ./internal/command -run TestImpactLanguageFixtures -count=3
go test ./internal/engine/conformance -run '^$' -fuzz '^FuzzParserRecovery$' -fuzztime=30s -parallel=2
```

The [fuzz target](../internal/engine/conformance/parser_fuzz_test.go) starts
with empty, malformed and valid inputs for every language. For inputs up to
8 KiB it parses and analyzes the same bytes twice, comparing the resulting
trees and metrics. The seed cases also run during ordinary Go tests.
This checks repeatability on the sampled inputs. It cannot establish
correctness for all programs or all language versions.
