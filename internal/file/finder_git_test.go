package file

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSource(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("// source\n"), 0o644))
}

// found returns what both ways of looking for files find in source.
func found(t *testing.T, source string, excludes ...string) []string {
	t.Helper()
	finder := Finder{Configuration: configuration.Configuration{SourcesToAnalyzePath: []string{source}, ExcludePatterns: excludes}}
	walked := finder.SearchMultiple([]string{".cs"})[".cs"].Files
	assert.ElementsMatch(t, walked, finder.Search(".cs").Files, "the single walk and the search by extension disagree")
	return walked
}

func TestFilesUnderGitAreNeverAnalyzed(t *testing.T) {
	root := t.TempDir()
	writeSource(t, filepath.Join(root, "Main.cs"))
	revision := filepath.Join(root, ".git", "ast-metrics-architecture", "src-check")
	writeSource(t, filepath.Join(revision, "Main.cs"))
	writeSource(t, filepath.Join(root, ".github", "Tool.cs"))

	// no exclude pattern names .git, as in the file `init` writes
	assert.ElementsMatch(t, []string{filepath.Join(root, "Main.cs"), filepath.Join(root, ".github", "Tool.cs")}, found(t, root, "/vendor/"))

	// a past revision laid out there is analyzed when it is the source
	assert.Equal(t, []string{filepath.Join(revision, "Main.cs")}, found(t, revision, "/vendor/"))
}

func TestASourceMayBeASymbolicLink(t *testing.T) {
	root := t.TempDir()
	writeSource(t, filepath.Join(root, "project", "src", "Main.cs"))
	writeSource(t, filepath.Join(root, "project", "vendor", "Dep.cs"))
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(root, "project"), link); err != nil {
		t.Skip("no symbolic link here: ", err)
	}

	assert.Equal(t, []string{filepath.Join(link, "src", "Main.cs")}, found(t, link, "/vendor/"))
}
