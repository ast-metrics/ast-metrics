# How impact finds related tests

The [language fixtures](../internal/command/impact_languages_test.go) each contain
a small example in which one test depends on a production file. The check looks
for the exact path from that test to the file, checks that no other file was
suggested as a test, and repeats the analysis to check for stable results.

| Language | Dependency used in the fixture | Expected test file |
| --- | --- | --- |
| Go | Function call in the same package | `price_test.go` |
| Python | Named import from a local module | `test_price.py` |
| TypeScript | Relative import without an extension | `price.test.ts` |
| Java | Class reference in the same package | `shop/PriceTest.java` |
| C# | Class reference through a namespace import | `PriceTests.cs` |
| PHP | Imported class | `PriceTest.php` |
| Ruby | Relative require | `spec/price_spec.rb` |
| Rust | Crate module import | `src/price_test.rs` |
| C++ | Local header include | `price_test.cpp` |

Run the checks from the repository root.

```sh
go test ./internal/command -run TestImpactLanguageFixtures -count=3 -v
```

These fixtures check static dependencies. They do not execute the sample
projects, establish coverage, or check every framework. A reference can
suggest an entire test file even when only one test uses the changed code.
Dynamic imports, generated sources and runtime dispatch can hide dependencies.

Rust permits production and test code in one module. The Rust fixture keeps
`src/lib.rs` in the production group even though it declares a test module
with `#[cfg(test)]`. The classifier recognizes the `_test.rs` suffix and
test-only declarations. Custom test macros and mixed helper files can be
missed.
