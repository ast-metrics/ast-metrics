# Updating the sample pull request

The static file at `docs/review.html` is CLI output from the synthetic shop in
[AST Metrics v0.46.0](https://github.com/ast-metrics/ast-metrics/tree/v0.46.0).
It needs no server, user data or network requests. To regenerate it, run the
following from the documentation branch with Git, Python 3 and Go installed.

```sh
out="$PWD/docs/review.html"
tmp=$(mktemp -d)
git archive v0.46.0 | tar -x -C "$tmp"
(
  cd "$tmp"
  go build -o ast-metrics ./cmd/ast-metrics
  python3 scripts/demo-review.py ./ast-metrics sample
  cd sample/shop
  ../../ast-metrics review --base main -o "$out"
)
```

Check the payment history at `#watch-0-0`, the import cycle at `#change-0`
and the shipping function at `#complexity` when updating the example.
The shop uses fixed commits. Keep its file names and commit IDs in sync
with the homepage and README. Never substitute a private review.
