package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestReviewCacheMatchesFullReview(t *testing.T) {
	root := t.TempDir()
	inRepository(t, root, "init", "-q", "-b", "main")
	writeIn(t, root, "go.mod", "module example.com/shop\n")
	writeIn(t, root, "src/pay.go", "package src\nfunc Pay() {}\n")
	writeIn(t, root, "src/order.go", "package src\nfunc Order() {}\n")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "initial")
	run := func(cache, limit string) string {
		t.Helper()
		t.Setenv("AST_METRICS_REVIEW_CACHE", cache)
		config := configuration.NewConfiguration()
		require.NoError(t, yaml.Unmarshal([]byte("requirements:\n  rules:\n    volume:\n      max_loc: "+limit+"\n"), config))
		require.NoError(t, config.SetSourcesToAnalyzePath([]string{filepath.Join(root, "src")}))
		var out bytes.Buffer
		cmd := NewReviewCommand(config, &out, []engine.Engine{&golang.GolangRunner{}})
		cmd.Format, cmd.BaseRef = "json", "HEAD"
		require.NoError(t, cmd.Execute())
		require.Empty(t, config.ReviewCacheDir)
		return out.String()
	}
	verify := func(limit string) string {
		t.Helper()
		want := run("off", limit)
		require.JSONEq(t, want, run("", limit))
		require.JSONEq(t, want, run("", limit))
		return want
	}
	verify("20")
	entries, err := os.ReadDir(filepath.Join(root, ".git", "ast-metrics-review"))
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	writeIn(t, root, "src/pay.go", "package src\nfunc Pay() {\n"+strings.Repeat(" if true { return }\n", 22)+"}\n")
	changed := verify("20")
	require.Contains(t, changed, "new-violation:")
	var result struct{ Summary struct{ FilesChanged int } }
	require.NoError(t, json.Unmarshal([]byte(changed), &result))
	require.Equal(t, 1, result.Summary.FilesChanged)
	require.NotContains(t, verify("100"), "new-violation:")
	inRepository(t, root, "mv", "src/order.go", "src/moved.go")
	verify("20")
	require.NoError(t, os.Remove(filepath.Join(root, "src", "pay.go")))
	writeIn(t, root, "src/new.go", "package src\nfunc New() {}\n")
	verify("20")
}
