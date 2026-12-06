# Checking the graph against reference tools

The architecture is only as right as the imports it is read from. These
scripts compare the graph `archdump` writes with what the reference tool of
each language reads of the same project.

    go build -o /tmp/archdump ./internal/architecture/audit/archdump
    export ARCHDUMP=/tmp/archdump

| Language   | Reference                         | Script                                            |
|------------|-----------------------------------|---------------------------------------------------|
| Python     | grimp (behind import-linter)      | `py_graph.py <repo> <src dir> <package,...>`       |
| Go         | `go list`                         | `go_graph.py <repo>`                              |
| TypeScript | the TypeScript compiler           | `ts_check.py <repo> <tsconfig> <root dir>...`      |
| PHP        | nikic/php-parser                  | `php_check.py <repo>` (`PHPREF`: where it is installed) |

Each prints how many of the reference's dependencies were found, how many of
ours the reference does not know, and the first of both. A defect found this
way gets a case in `codegraph/resolution_test.go`.

## Checking the layers against declared architectures

Some projects write their layers down and enforce them in CI. Their code is
then a ground truth: the imports their rules allow must not be reported as
running against the layers, and the exceptions they list must be.

| Declared with  | Script                                              |
|----------------|-----------------------------------------------------|
| import-linter  | `layers_importlinter.py <repo> <src dir>`           |
| deptrac        | `layers_deptrac.py <repo>` (`DEPTRAC`: its binary)   |

`archdump -cover` levels the declared modules instead of the components of
the map, and `-groups` any set of files, so that the comparison is on the
layering itself and not on how the map cuts the project.

## Checking cognitive complexity against reference tools

`cogdump <dir>` writes the score of every function. Each script compares it,
function by function, with the tool the language's community uses.

| Language   | Reference                                   | Script                       |
|------------|---------------------------------------------|------------------------------|
| Go         | gocognit                                    | `cog_go.py <repo>` (`GOCOGNIT`) |
| TypeScript | SonarSource's `sonarjs/cognitive-complexity` | `cog_ts.py <repo> <dir>` (`ESLINTDIR`: where ESLint, the plugin and a flat config are) |
| Python     | complexipy                                  | `cog_py.py <repo> <dir>` (`COMPLEXIPY`) |

One difference is by design and shows in the last two: a function declared
inside another is scored on its own here, where those tools fold it into the
function around it. The totals of a file meet; the function that carries
the score does not.

## What a studied model adds, and what it was checked against

Three measures come from what architects of large systems look at besides
the direction of dependencies: how far a change reaches (the propagation
cost of MacCormack, Rusnak and Baldwin, read from the files), what a
component shows of itself (the files the others import), and what changes
together in the history without an import saying so. They are covered by
`arch/depth_test.go` on a project small enough to count by hand.

What changes together is checked against code-maat, the reference for
reading a history this way: `cochange_maat.py <page> <repo>` (`CODEMAAT`:
the standalone jar) runs its coupling analysis over the same commits, with
the components of the page as its groups, and lists the pairs side by side.
The propagation cost was not compared with another tool yet.
