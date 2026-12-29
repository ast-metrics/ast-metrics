# Project gallery

The gallery is a curated set of public repositories. No submissions or remote
analyses run on the site. The initial snapshots were generated with the CLI
built from [v0.46.0](https://github.com/ast-metrics/ast-metrics/tree/v0.46.0).
The two tags per project are examples, chosen to show different parts of the
dependency graph. They are not a benchmark or the latest upstream versions.

## Reproduce the reports, maps and comparison

With Python 3.12+, Git and that version of AST Metrics, run from the documentation branch:

```sh
python3 gallery/refresh.py vue --binary /path/to/ast-metrics
git diff --stat docs/gallery/vue gallery/reports/vue.zip
mkdocs serve
```

Use `all` in place of `vue` for the whole gallery. [projects.json](projects.json)
records both full commit hashes for each repository. The refresh script fetches
only those tags with depth 1, checks the hashes, runs `ast-metrics arch` on
each checkout and compares exact endpoints with `--since` and `--to`.
It never builds the target project. The resulting reports have no deep Git
history. Do not interpret absence of historical suggestions as evidence that
files change independently.

## Add a project

1. Add a unique lowercase slug, name, primary language, public GitHub repository
   and two ordered tag/commit pairs. Pick a project you have permission to publish
   analysis of. Include public sources only.
2. Run the refresh script for the slug. Review the maps, comparison and unpacked HTML reports for
   unintended content, including local paths and embedded data. Check both
   snapshots against the source tags before committing.
3. Commit the manifest and exports together. Run `mkdocs build --strict` and
   check both release selections, the highlighted component and the comparison.
   A link like `/gallery/?release=earlier#vue` opens the Architecture section of the earlier report.

The build hook reads the map embedded in each archived report.
It counts unique directed links in the initial map, excluding intra-component
edges. The file count comes from the map's file list. Colors distinguish
illustrations and have no scoring meaning. In both directions a pair of nodes
may share the same arc. Open the map for direction and import evidence.
Only the small previews are in the gallery index. Both the preview and Open map lead to the Architecture section of the report. The preview also selects the highlighted component.
Open report loads the CLI dashboard for the selected release. Styles and charts
in this dashboard use the same external CDNs as the CLI. Reports are generated
from git archives, without repository history, test coverage or external linter
inputs. The build expands gallery/reports/<slug>.zip under the project directory.
The archive comment records both commits. Identical language datasets share a
single script. Report titles and the sidebar identify the project and release.

## Checks

Run `python3 -m unittest discover gallery` to validate the snapshots and link counts.
For the optional browser checks, install Playwright and Chromium in your development
environment. With `mkdocs serve` running, run `node gallery/check.mjs`.
Set `CHROME_BIN` to use an existing browser. The checks open each component deep
link, exercise search and release selection across a reload, and visit every report and comparison.
