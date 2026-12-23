# Measuring review performance

Run from the root of AST Metrics with Python 3.9+, Git and tar on Linux or macOS.
Build both executables with the same Go version and flags. Pass a fixed revision
so the source corpus stays the same even when the binary changes.

```sh
python3 scripts/benchmark-review.py --ref f5672f5 --runs 5 /tmp/before /tmp/after > results.json
```

The script exports the revision's internal directory and Go module files into
a temporary Git repository. It measures the entire CLI including process startup,
Git worktrees, architecture and report generation. The original checkout stays
untouched. Each scenario adds enough branches to trigger complexity findings in
zero, one or ten production Go files. Edits accumulate, as they do during development.

- The first sample is recorded separately. Only the initial scenario starts with
  an empty project cache. Filesystem caches are never flushed.
- Subsequent runs alternate binary order. Median and nearest-rank p95 use these
  warm samples. Use at least 20 for a meaningful p95. Peak RSS includes the first
  sample and measures the CLI process, excluding concurrent Git memory.
- A different JSON verdict, finding, footprint, or changed-file count aborts the
  comparison. Results cover a synthetic single-commit history, not a long-lived repo.
- A separate HTML run on the ten-edit tree records wall time, peak RSS and total
  output bytes. It does not measure browser rendering.

Record the CPU model, power mode, Go version and build flags alongside the JSON.
Keep environment variables and background load stable across comparisons.
