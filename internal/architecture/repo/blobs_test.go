package repo

import (
	"bufio"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReadBlobsUsesTheCommit(t *testing.T) {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	paths := []string{"a file.go", "empty.go"}
	put(t, dir, paths[0], "version one\n")
	put(t, dir, paths[1], "")
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-qm", "first")
	put(t, dir, paths[0], "version two")
	r, err := Open(dir)
	require.NoError(t, err)
	sha, err := r.Resolve("HEAD")
	require.NoError(t, err)
	got := map[string]string{}
	err = r.ReadBlobs(sha, paths, func(name string, data []byte) { got[name] = string(data) })
	require.NoError(t, err)
	require.Equal(t, map[string]string{"a file.go": "version one\n", "empty.go": ""}, got)
}

func TestReadBatchRejectsIncompleteData(t *testing.T) {
	for _, input := range []string{"abc missing\n", "abc blob 5\nhi\n", "abc blob 2\nhi", "abc tree 3\nabc\n"} {
		err := readBatch(bufio.NewReader(strings.NewReader(input)), []string{"file.go"}, func(string, []byte) { t.Fatal("unexpected data") })
		require.Error(t, err)
	}
}
