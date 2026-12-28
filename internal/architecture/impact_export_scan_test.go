package architecture

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/stretchr/testify/require"
)

func TestImpactUnreadableScope(t *testing.T) {
	dir := t.TempDir()
	graph := &codegraph.Graph{}
	impact := &Impact{}
	for _, file := range []string{"a/api.go", "a/missing.go", "b/api.go", "c/broken.go"} {
		graph.Files = append(graph.Files, codegraph.File{Path: file})
		impact.Targets = append(impact.Targets, file)
		if file == "a/missing.go" {
			continue
		}
		name := filepath.Join(dir, file)
		require.NoError(t, os.MkdirAll(filepath.Dir(name), 0755))
		src := "package api\nfunc Get() int"
		if file == "c/broken.go" {
			src = "package api\nfunc ("
		}
		require.NoError(t, os.WriteFile(name, []byte(src), 0644))
	}
	exports, skipped := goAPI.scan(impact, &repo.Repo{Root: dir}, graph, nil)
	require.Equal(t, []string{"a", "c"}, skipped)
	require.Len(t, exports, 1)
	require.Equal(t, "b/api.go", exports[0].File)
	require.Empty(t, exports[0].Change)
}
