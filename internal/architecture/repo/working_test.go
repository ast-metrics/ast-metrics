package repo

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadWorkingFiles(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "project")
	require.NoError(t, os.Mkdir(root, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "outside"), []byte("private"), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "inside"), []byte("ok"), 0600))
	r := Repo{Root: root}
	paths := []string{"missing", "../outside", "inside"}
	var visited []string
	err := r.ReadWorkingFiles(paths, func(name string, src []byte, err error) {
		visited = append(visited, name)
		if name == "inside" {
			require.NoError(t, err)
			require.Equal(t, "ok", string(src))
		} else {
			require.Error(t, err)
			require.Empty(t, src)
		}
	})
	require.NoError(t, err)
	require.Equal(t, paths, visited)
}
