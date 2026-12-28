package command

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReviewCacheDropsOldEntriesOncePerDay(t *testing.T) {
	root := t.TempDir()
	entry := func(build, name string, age time.Duration) string {
		file := filepath.Join(root, build, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0700))
		require.NoError(t, os.WriteFile(file, []byte("x"), 0600))
		when := time.Now().Add(-age)
		require.NoError(t, os.Chtimes(file, when, when))
		return file
	}
	old, recent := entry("a", "old", 2*reviewCacheAge), entry("b", "recent", time.Hour)
	pruneReviewCache(root)
	require.NoFileExists(t, old)
	require.FileExists(t, recent)
	old = entry("a", "old", 2*reviewCacheAge)
	pruneReviewCache(root)
	require.FileExists(t, old)
}
