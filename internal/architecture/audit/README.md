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
