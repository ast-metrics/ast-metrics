# Architecture maps and comparisons

## Explore dependencies offline

Open the architecture HTML file in a browser. The diagram and search work without a server.

- Choose **Group by folder** for an overview when the map has several levels. Use **Detailed map** to separate nested components again. Two folders can import each other even if no individual files form a cycle.
- Enter a component in **From** and press Enter. **Look inside** opens its subcomponents. **Browse files** lists the analyzed paths and line counts. Filter by any part of a path. Select a path to copy it into your editor's file search.
- Enter a second component in **To** to find a shortest chain of imports on this map. The first component depends on the second. Each step includes example imports. **Show path only** hides unrelated components. Swap the endpoints to check the reverse direction.
- Copy the URL to return to a selection. To share it, send the same HTML file and the part of the URL starting with #. A local file URL alone only works on your machine.
- Press Escape to clear a selection, then again to return to the parent map.

A dependency path describes imports between components. It does not show a runtime call chain. Unresolved imports and files excluded from the analysis can leave gaps. Historical snapshots do not borrow the current revision's file list.

Review paths and repository information before publishing an HTML report. The file browser includes relative paths and sizes without embedding source bodies.

## Export a map

```sh
ast-metrics arch --output architecture.svg
ast-metrics arch --output architecture.mmd
ast-metrics arch --output architecture.html
```

Use the SVG in a README with `![Dependency map](architecture.svg)`. Paste
the contents of the `.mmd` file into a Mermaid code block, or open the HTML
file offline to explore the project. Arrows point from a component to the
one it uses. The static maps group components and skip Git history.

The file extension selects the format. Use `--format svg` or
`--format mermaid` to write the diagram to standard output. The current
map uses the working tree. For a comparison, use
`ast-metrics arch --since main --output changes.json`.

## Compare two commits

```bash
ast-metrics arch --since main --to HEAD -o changes.html
ast-metrics arch --since v1 --to v2 --format json
```

These comparisons use the exact endpoints, excluding local edits and untracked files. Use `--since main` alone to include the working tree.

To locate the commit that added or removed each link, use `ast-metrics arch --since HEAD~5 --to HEAD --trace -o changes.html`. This replays each first-parent commit and can take time on large ranges. Merges are attributed to the merge commit. The last matching link transition may predate the completion of a cycle. When component boundaries change, some links may have no match.

## Show the architecture change in a pull request

```bash
ast-metrics arch --since main -o changes.md
ast-metrics arch --since main -o changes.html
```

The comparison starts where your branch left `main`, so what landed there since is not counted as yours. Paste the Markdown into your PR. It lists up to eight changes, with new cycles
first, the path back to the caller and example imports. Compare with the
working tree, including uncommitted edits. Use the actual base ref in CI.
With `--strict`, the file is written even when the architecture check fails.
The command does not post anything.

Open the HTML file offline to filter by component, file or change type.
Select a change to compare the same components before and after the edit.
A solid highlighted arrow marks an added import. A dashed one marks a removal.
**Save SVG** downloads the selected comparison as a standalone diagram.
Check component names and file paths before sharing it.
Use **Copy architecture summary** to copy the same Markdown as the CLI. A link to a
change works for anyone with access to the same report file.

## See what got harder to follow

Open **Complexity** in the HTML comparison. Switch between cognitive complexity
(nesting and control flow) and cyclomatic complexity (decision paths). Select
**Increased** or **Decreased** to review existing functions first. The chart
compares functions by file, class and name. New and removed functions are
listed separately. A rename or move may produce one of each. Ambiguous names
and unreadable or invalid files are reported separately. Use **Explain score**
to see the line numbers and points behind each total. **Link to this score**
restores the selected function and metric within the same HTML file.
**Copy explanation** copies a Markdown note for that function only.

## See which files usually change together

Open **Review hints** in the HTML comparison. Select a changed file to see
untouched files often edited alongside it. Each percentage uses the selected
file’s history as its denominator. Select a commit to copy a local
`git show --stat` command. Nothing is run by the report. **Copy review hint** copies the selected pair,
its frequency and up to three recent example commits.

The report samples up to 300 non-merge commits with a parent, starting at
the base revision. It ignores whitespace-only edits and commits touching
more than 30 files. A pair must change together at least three times and
in at least half the changes to the selected file. Only analyzed paths
present on both sides qualify. Renames and shallow history can hide matches.
These hints never affect `--strict` or the PR summary. The HTML includes
repository paths and abbreviated commit IDs. Check them before sharing.

## Try it on a sample shop

```bash
go build -o ./ast-metrics ./cmd/ast-metrics
python3 scripts/demo-review.py ./ast-metrics ../ast-metrics-demo
```

The script creates a TypeScript and Python shop in a new directory, with ten commits and one pending change, then prints the address of its report. Select **New cycle**, then follow **Review hints** beside `payments/pay.ts`.
