package scm

import (
	"crypto/sha1" // Git blob identifiers in SHA-1 repositories.
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// MatchesTree is a shortcut for an entirely unchanged checkout. Git diff
// alone can miss ignored files, clean filters and assume-unchanged entries.
// A negative answer always means the caller must use the normal comparison.
func (git *GitRepository) MatchesTree(commit string) bool {
	// Give changed checkouts back to the reviewer before reading every blob.
	if _, err := git.output("diff", "--quiet", "--no-ext-diff", commit, "--"); err != nil {
		return false
	}
	tree, err := git.output("ls-tree", "-rz", commit)
	if err != nil {
		return false
	}
	expected := make(map[string]string)
	for _, entry := range strings.Split(tree, "\x00") {
		if entry == "" {
			continue
		}
		header, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || (fields[0] != "100644" && fields[0] != "100755") {
			return false // Includes symlinks and submodules.
		}
		expected[path] = fields[2]
	}
	// Bound the extra I/O for repositories containing large assets.
	remaining := int64(64 << 20)
	buffer := make([]byte, 32<<10)
	err = filepath.WalkDir(git.Path, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == filepath.Join(git.Path, ".git") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(git.Path, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		id, found := expected[name]
		if !found || !entry.Type().IsRegular() {
			return fs.ErrInvalid
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > remaining {
			return fs.ErrInvalid
		}
		remaining -= info.Size()
		if !matchesBlob(path, info.Size(), id, buffer) {
			return fs.ErrInvalid
		}
		delete(expected, name)
		return nil
	})
	return err == nil && len(expected) == 0
}

func matchesBlob(path string, size int64, id string, buffer []byte) bool {
	var h hash.Hash
	switch len(id) {
	case sha1.Size * 2:
		h = sha1.New()
	case sha256.Size * 2:
		h = sha256.New()
	default:
		return false
	}
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	fmt.Fprintf(h, "blob %d\x00", size)
	n, err := io.CopyBuffer(h, io.LimitReader(file, size+1), buffer)
	return err == nil && n == size && hex.EncodeToString(h.Sum(nil)) == id
}
