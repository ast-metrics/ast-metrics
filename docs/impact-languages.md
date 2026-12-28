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

## When Go imports a whole package

A Go file can import a package for its side effects, for example
`import _ "example.com/shop/drivers"`. The resolver keeps every candidate
when it cannot narrow the import to files using names in the source.
With `--explain`, a path through such an import looks like this.

```text
main.go → drivers/postgres.go
  main.go imports package drivers. The exact file is uncertain.
```

The optional JSON array `packageImports` names the importing file (`from`)
and the directory (`directory`) at each such step. The path's `snapshot`
indicates which revision supplied the evidence. A missing annotation does
not prove a call. This marker only covers Go's package fallback during
name resolution. Test files and other languages can use different heuristics.

## Go tests that share helpers

If `basket_test.go` calls a helper declared in `helper_test.go` and that helper
depends on `price.go`, both test files can appear in the suggestions. Use
`--explain` to see the chain. A one-step limit excludes the indirect test.
Helpers are matched by name in the same directory and Go package. The search
includes package-level declarations in test files. It does not resolve calls
through reflection, select a build configuration, or run individual tests.
Normal architecture reports keep their own graph without these extra edges.

[Replay historical edits](../scripts/check-impact-history.md) to check which
co-edited tests appeared in the suggestions and where they ranked.

[Compare suggestions with Go statement coverage](../scripts/check-impact-coverage.md)
for an independent check using the installed Go standard library.

## Go tests and package-wide matches

The impact graph resolves the names used by each Go test against production
declarations. A test of `Total` no longer appears for every other file in
its package. Test helpers stay separate from the production index. The
resolver preserves existing edges to files containing `init` functions,
including registrations looked up dynamically by name. This is conservative.
It cannot prove which registered function runs. Reflection, indirect method
dispatch and package variable initialization can still hide dependencies.
