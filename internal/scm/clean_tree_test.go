package scm

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMatchesTreeRequiresIdenticalWorkingFiles(t *testing.T) {
	repo := newTestRepository(t)
	repo.write("file with spaces.go", "package example\n")
	repo.write(".gitignore", "hidden.go\n")
	repo.git(repo.path, "add", "-A")
	repo.git(repo.path, "-c", "user.name=t", "-c", "user.email=t@example.org", "commit", "-qm", "first")
	r := GitRepository{Path: repo.path}
	require.True(t, r.MatchesTree("HEAD"))
	require.False(t, r.MatchesTree("absent"))
	for _, name := range []string{"hidden.go", "extra.go"} {
		repo.write(name, "package example\n")
		require.False(t, r.MatchesTree("HEAD"), name)
		require.NoError(t, os.Remove(filepath.Join(repo.path, name)))
	}
	repo.git(repo.path, "update-index", "--assume-unchanged", "file with spaces.go")
	repo.write("file with spaces.go", "package changed\n")
	require.False(t, r.MatchesTree("HEAD"))
	repo.git(repo.path, "update-index", "--no-assume-unchanged", "file with spaces.go")
	repo.git(repo.path, "add", "-A")
	require.False(t, r.MatchesTree("HEAD"))
	repo.git(repo.path, "mv", "file with spaces.go", "moved.go")
	require.False(t, r.MatchesTree("HEAD"))
	require.NoError(t, os.Remove(filepath.Join(repo.path, "moved.go")))
	require.False(t, r.MatchesTree("HEAD"))
}
