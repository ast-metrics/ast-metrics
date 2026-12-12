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

## Copies, against jscpd

`arch.ReadCopies` finds the code that exists in more than one place: six
lines or more that say the same, once blank lines, comments, imports and
layout are set aside. jscpd (`--min-lines 6 --min-tokens 50`, tests ignored)
was run on the same code, and `copies_jscpd.py` compares the two line by
line, over the lines of the map that say something:

| Project     | jscpd | Here  | Both  | Of ours, found by jscpd | Of jscpd's, found here |
|-------------|-------|-------|-------|-------------------------|------------------------|
| nest        | 4,443 | 3,624 | 3,270 | 90%                     | 74%                    |
| ast-metrics | 3,469 | 2,358 | 2,168 | 92%                     | 63%                    |

What is marked here and not by jscpd are short copies inside one file,
under its fifty tokens. What jscpd marks and is not marked here are clones
of fewer than six lines that say something (jscpd counts braces and blank
lines), and the first and last lines of a clone, which it matches by
token and which differ as lines. The reading here is the stricter of the
two on purpose: a line it marks is a line someone will have to change in
two places.

## Smells

The smells of `arch/smell.go` follow the rules published for Arcan
(hub-like dependency, unstable dependency) and by Mo, Cai, Kazman et al.
(unstable interface), each tested on a project built for it. They were not
compared with the output of those tools, which are not freely available.
The threshold of the god component is ours: the papers derive theirs from a
benchmark they do not publish.

## Rust, against rust-analyzer

`rs_graph.py` compares the imports read between the files of a crate with
the module dependencies cargo-modules reads with rust-analyzer
(`--cfg-test`). A `mod x;` is set aside on both sides: cargo-modules draws
it as an ownership, not as a use. On six crates of ripgrep:

| Crate         | Reference | Here | In both |
|---------------|-----------|------|---------|
| grep-searcher | 24        | 25   | 24      |
| grep-printer  | 31        | 32   | 31      |
| ignore        | 27        | 28   | 27      |
| grep-regex    | 14        | 14   | 14      |
| grep-matcher  | 1         | 1    | 1       |
| grep-cli      | 9         | 9    | 9       |

Nothing is missed. The three edges found here only are uses of a constant
(`crate::MAX_LOOK_AHEAD`, `DEFAULT_TYPES`), which cargo-modules does not
draw. One edge was missed before this comparison, a path written where it
is used (`stats: crate::stats::Stats`) with no `use` to bring it in: such
paths are now read.

## Propagation cost, computed twice

No free tool computes the propagation cost of MacCormack, Rusnak and
Baldwin. `propagation.py` computes it again from the imports alone, with a
plain search from every file and none of the code the page uses (groups of
files that import each other, sets of bits). The two agree:

| Project     | Files | propagation.py | The page |
|-------------|-------|----------------|----------|
| nest        | 728   | 24.83%         | 25%      |
| a PHP application, private | 1,116 | 1.67% | 1.7% |
| ast-metrics | 275   | 11.80%         | 12%      |
| another, private | 1,989 | 8.40% | 8.4% |

It checks the arithmetic, not the imports: those are checked language by
language above.

## Java, against what the files write

Building a Java project to ask a compiler for its dependencies was not
possible here. `java_graph.py` checks two things with nothing but the text
of the files. An import names a class in full, so `import a.b.C;` is the
file that declares C in package a.b: every such import must be read. And a
class of the same package is used without an import: every file that
writes the name of one, outside comments and strings, depends on it.

| Project          | Imports written | Read here | Names of the package written | Read here |
|------------------|-----------------|-----------|------------------------------|-----------|
| spring-petclinic | 24              | 24        | 67                           | 67        |
| junit5           | 8,211           | 8,211     | 2,323                        | 2,266     |

This comparison found that no dependency inside a package was read at
all, that a type nested in another answered to the name of the package
(`a.b.Inner` for `a.b.Outer.Inner`), and that the types named in the
arguments of an annotation (`@ExtendWith(Timing.class)`) and in a method
reference (`Util::go`) were missed. All four are fixed. Of the 57 names of
junit5 still unread, those looked at are the script's own mistakes: a name
that is also a type nested in the file, or one written in full elsewhere in
the file.

## C#, against what the files write

A `using` names a namespace, which any number of files declare: read as a
dependency on all of them, it gave a file that needs one type of forty
forty dependencies. What a file depends on is now the types it names,
looked up the way the compiler does: in its namespace, in those that
enclose it, in those it uses. `csharp_graph.py` checks it with the text
alone: a file that writes the name of the type another file is named
after, with the namespace of that type in sight, depends on it.

| Project   | Names written | Read here | Dependencies before | Now    |
|-----------|---------------|-----------|---------------------|--------|
| bitwarden | 22,780        | 97.7%     | 73,056              | 39,753 |
| jellyfin  | 11,999        | 93.2%     | not measured        | 18,454 |

The names still unread that were looked at are the script's mistakes: a
property called like a type (`dateTaken.Value.Year`, `Year.cs`), a word in
a `#region`. A using none of whose types the file names still counts for
all of its namespace (7,744 dependencies of bitwarden's 39,753): extension
methods are called without naming their class, and nothing in the syntax
tells them from a using that is not needed. `global using` is read like any
other, in the file that writes it only.

`global using` is not followed: a using declared once for a whole project.
In bitwarden, efcore, Avalonia and jellyfin the 12 files that hold one name
libraries only (Xunit, NUnit, Avalonia's test helpers), which are out of
the map anyway.

## Go, against the type checker

An import of Go names a package. Read as written, a file depended on every
file of the packages it imports and on none of its own, which it uses
without an import: right for the map, whose components are directories,
wrong for everything counted per file (what a change reaches, the core).
`codegraph/golang.go` now keeps the files that declare the names a file
uses, and those that hold the methods it calls of the types it names.

`gotruth/main.go.txt` (a program on `golang.org/x/tools/go/packages`, kept
as text so that the module does not depend on it) asks the type checker of
Go for the truth: a file depends on another when it uses a function, a
type, a variable, a constant, a method or a field the other declares.
`go_graph.py` compares. Before, on ast-metrics: 59.5% of the type
checker's dependencies read, 22.0% of ours confirmed.

| Project     | Type checker | Read here | Of those the file writes | Of ours, confirmed |
|-------------|--------------|-----------|--------------------------|--------------------|
| ast-metrics | 1,043        | 95.7%     | 97.9%                    | 99.7%              |
| cli         | 3,389        | 96.2%     | 98.8%                    | 99.1%              |
| prometheus  | 1,983        | 96.6%     | 98.0%                    | 85.6%              |
| hugo        | 3,219        | 81.0%     | 92.5%                    | 95.5%              |
| gin         | 133          | 97.7%     | 97.7%                    | 93.5%              |
| fzf         | 183          | 95.1%     | 95.1%                    | 97.8%              |
| chi         | 34           | 94.1%     | 94.1%                    | 97.0%              |

The type checker also counts what comes through a type: a file that reads
`site.Deps.Log` depends on the file that declares `Deps`, whose package it
never imports. 401 of hugo's dependencies are of that kind, and they are
out of reach of a reading that does not type the code. The third column
leaves them out: it counts the dependencies on the file's own package and
on the packages it imports.

Every dependency read here that the type checker does not confirm leads
to a package the file does import. Most are packages imported for what
they do when loaded (`import _ "plugins"`), which are kept whole: 314 on
prometheus, whose plugins register themselves that way.

## C and C++, against clang

`cpp_graph.py` gives every file to `clang -H`, which prints the files it
opens, a dot per level: one dot is an include the file writes itself.

| Project | Includes clang follows | Read here | Read here besides | Of which clang reaches further down |
|---------|------------------------|-----------|-------------------|--------------------------------------|
| leveldb | 344                    | 344       | 273               | 273                                  |
| fmt     | 132                    | 132       | 61                | 36                                   |

What is read besides the includes are the types a file names: it depends
on the file that declares them, wherever in the chain of includes that
file is. Before this comparison the declaring file was looked up by name
alone, anywhere in the repository: half the dependencies of leveldb (381 of
725) led to a file clang never opens, a `Benchmark` class of another
program for instance. A type is now looked up among the files the includes
reach. The 25 dependencies of fmt clang does not reach are includes it does
not follow as it was run: one behind a macro (`format-inl.h`), and the
headers of gtest, whose directory it was not given.

## Lines rewritten within two weeks, against git blame

The page says how much of what a year of commits wrote was removed or
changed less than 14 days later, for the commits that name a coding
assistant and for the others. A line is followed by what it says, in one
pass over `git log -p`, because the history is not a line and following
positions through it is what `git blame` does, at a cost: a blame per hunk.

`rework_blame.py` pays that cost. For every line a commit of the year
removes, it asks `git blame` which commit wrote it, and applies the same
rules (lines that say something, not moved by the commit, in a file of the
model, written more than two weeks ago).

| Project     | Commits | Lines written | Rewritten early, here | By git blame |
|-------------|---------|---------------|-----------------------|--------------|
| ast-metrics | 298     | 25,067        | 1,257                 | 1,250        |
| tokio       | 514     | 4,095         | 198                   | 200          |
| caddy       | 442     | 7,186         | 81                    | 100          |
| flask       | 57      | 211           | 4                     | 4            |

Following a line by its content errs when a file holds the same line
several times and one of them is removed: it is taken for the latest
written. On caddy it goes the other way, in one file (`formatter.go`, 7
against 25).

What neither sees: a pull request squashed on merge hides the rework
inside it, and generated files a model does not hold are left out (the
data of the Intl component of Symfony alone was about 139,000 such lines in a first measure).
