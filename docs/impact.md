# Find what to change, and what a change touches

## Choose where to refactor first

```bash
ast-metrics plan
ast-metrics plan --limit 5 -o plan.md
ast-metrics plan --explain
ast-metrics plan --format json
```

The default shortlist includes up to three suggestions. Start with the highlighted branch or the import inside a cycle. Run `ast-metrics impact <file>` to find tests before editing.

Candidates have a function with cognitive complexity ≥ 5 or cyclomatic complexity ≥ 6, or an import inside a component cycle. Each cyclic group gets one suggestion. Scores favor complex code that changes frequently, has many importers, lacks visible direct test imports or relies heavily on one author. Use `--explain` to see the weights. Import links can be package-wide in Go and cannot establish coverage. History uses non-merge commits from the last year when available. Effort is a relative estimate, independent of the priority score.

## Trace the impact of a change

See the [language examples and limits](impact-languages.md) for how tests are selected.

```sh
ast-metrics impact src/store.go
ast-metrics impact src/billing
ast-metrics impact
ast-metrics impact --base origin/main --format json
```

Pass files or directories relative to `--root` (default `.`) to inspect the current
source graph. For a directory, its own tests are among the suggestions. Without arguments, `impact` checks the whole Git working tree
against HEAD, including staged changes and untracked files that Git does not
ignore. Use `--base` to include changes since the common ancestor with a branch.

Use `--explain` to see one shortest dependency path per result, such as
`api/show_test.go → api/show.go → store/get.go`. Paths marked
`(dependency found before the change)` explain dependencies that existed before a change, including
deletions. Changed files are excluded from the dependent lists. Suggested tests
come from static dependencies. Dynamic calls can be missed and no tests are run.

When the Go resolver keeps a whole imported package because it cannot
identify the exact file, `impact` marks the match as possible. Use `--explain`
to see which step is uncertain. JSON lists those steps under `packageImports`
on the affected paths. Among equally short paths in the same revision,
`impact` prefers the one with fewer such steps. All paths are static estimates.

For Go, look under **Changes to exported Go declarations** to see which
functions, methods on exported types and named interfaces were added, changed
or removed. Removed declarations point to the old file and line. Pass an
explicit file to list its current declarations. For example, run
`ast-metrics impact store/reader.go` before editing, then `ast-metrics impact`
after editing. Use `--tests-only` to skip this check.

The comparison uses declaration syntax. It ignores function bodies, parameter
names, comments and moves within a package. It does not resolve type aliases,
check compatibility, follow embedded interfaces or evaluate build tags.
Structs, variables, constants and test files are outside this check. JSON
includes `goExports` when there are results and `goExportsSkipped` for directories
where a source could not be read or parsed, or a declaration was ambiguous.

For TypeScript and TSX, `impact` lists exported interfaces, type aliases,
functions and variables initialized with arrow functions or function expressions.
It groups overloads, follows local export aliases and labels the default export
`default`. Moving a declaration to another module changes its import path.
Test files are excluded. JSON uses `typeScriptExports` and lists unreadable or
invalid files under `typeScriptExportsSkipped`.

This syntax check skips classes and re-exports from other modules. It ignores
function bodies, so a change to an inferred return type can go unnoticed.
Use the TypeScript compiler to check compatibility.

Use `--tests-only` for a focused list of suggested tests. From a Go module root,
`impact` also suggests a `go test` command for the affected packages
within that module, and the whole module beyond six packages.

Tests with shorter dependency paths come first. Among direct matches with
the same number of uncertain imports, `impact` puts a nearby test with the
same name first, such as `cart_test.go` for `cart.go` or `cart.spec.ts` for
`cart.ts`. This only ranks tests already found through dependencies.

Use `--max-depth 1` for direct dependencies only. Text shows up to ten entries
per section by default. Use `--limit 0` for all entries or `--format json` for
all paths within the requested depth and a list of skipped files.
