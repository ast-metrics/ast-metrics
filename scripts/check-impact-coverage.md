# Checking impact suggestions against executed tests

Run with Python 3.10+ and the Go toolchain used by AST Metrics.

```sh
python3 scripts/check-impact-coverage.py /tmp/before /tmp/after > coverage-comparison.json
```

The script compiles the installed standard library's `math/big` tests with
statement coverage. It runs each group of ordinary top-level `Test...`
functions from the same package and file, in short mode. It subtracts blocks
also covered when no tests run, including package initialization. Examples,
benchmarks, external-package tests and files with no matching tests are
outside this sample.

For static analysis, it copies the active Go sources and same-package test
files into a temporary module named `math/big`. This gives the resolver a
module root. The test binary runs against the original standard library.
Each pair of a production file with instrumented statements and a test file
counts once per binary. The JSON reports three counts.

- `matched` means the suggested test file executed at least one additional block.
- `missed` means a test file executed code without appearing in the suggestions.
- `unobserved` means a suggested test file executed no additional block in this run.

Static dependencies include types, constants, signatures, initialization
and code on branches skipped by these inputs. Some suggestions without
observed execution can still be useful. This is one package and platform,
not an estimate of correctness across Go projects.
