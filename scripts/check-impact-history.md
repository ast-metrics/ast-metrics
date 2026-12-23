# Checking impact suggestions against past edits

Run from the AST Metrics repository with Git, Python 3.12+ and a binary that
supports `impact --format json`. Use the same revision and the same ranges
for both binaries. The first 30 eligible commits are useful for development.
The next 20 provide a separate check.

```sh
python3 scripts/check-impact-history.py /tmp/ast-metrics --ref f5672f5 --commits 30 > first.json
python3 scripts/check-impact-history.py /tmp/ast-metrics --ref f5672f5 --skip 30 --commits 20 > next.json
```

The script walks non-merge commits affecting `internal/`, newest first.
A commit qualifies when it adds or modifies both a Go source and a Go test
under that directory. Deleted paths are excluded. A move counts at its new
path. For each commit the script extracts the repository's Go files and root
`go.mod` into a temporary directory. It asks the current binary about the
production files touched in that commit, without running any historical code.

Each observed pair of commit and edited test file counts once. `firstThree`
and `firstTen` count those pairs in the first three or ten suggestions.
`matched` covers the full list and `missed` counts absent pairs. Inspect the
path and rank in each case. Compare `suggestedSetSha256` for the same commit
to check whether a ranking change also changed the set of suggestions.

This measures agreement with past edits on one repository. A test edited in
the same commit can be unrelated. Other relevant tests may need no edits.
The counts cannot establish coverage or the safety of skipping a test.
