package treesitter

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
)

// CachedFile caches only parser output. Each read produces a fresh, mutable
// file. Directory-dependent work (test detection, anchoring relative imports)
// belongs after this call unless the runner supplies that context in extra.
func CachedFile(config *configuration.Configuration, language, path, extra string, src []byte, parse func() (*pb.File, error)) (*pb.File, error) {
	if config == nil || config.ReviewCacheDir == "" || StructureOnly.Load() {
		return parse()
	}
	// The key holds the exact bytes: positions in the tree count them, CR
	// included. The checksum the file carries ignores line endings, so that
	// a review sees the same file in a CRLF and an LF checkout.
	digest := sha256.Sum256(src)
	key := sha256.Sum256([]byte(language + "\x00" + filepath.Base(path) + "\x00" + extra + "\x00" + hex.EncodeToString(digest[:])))
	checksum := engine.ContentChecksum(src)
	name := filepath.Join(config.ReviewCacheDir, hex.EncodeToString(key[:]))
	if data, err := os.ReadFile(name); err == nil && len(data) > sha256.Size {
		body := data[sha256.Size:]
		sum := fileDigest(name, body)
		file := &pb.File{}
		if bytes.Equal(data[:sha256.Size], sum[:]) && unmarshalTree(body, file) &&
			file.Checksum == checksum && file.ProgrammingLanguage == language && file.Stmts != nil {
			file.Path = path
			return file, nil
		}
	}
	file, err := parse()
	if err != nil || file == nil {
		return file, err
	}
	file.Checksum = checksum
	if len(file.Errors) == 0 {
		if body, err := marshalTree(file); err == nil {
			saveFile(name, body)
		}
	}
	return file, nil
}

// A failed write is a cache miss next time. Readers never see a partial file.
func saveFile(name string, body []byte) {
	f, err := os.CreateTemp(filepath.Dir(name), ".tmp-")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	sum := fileDigest(name, body)
	_, err = f.Write(sum[:])
	if err == nil {
		_, err = f.Write(body)
	}
	if f.Close() == nil && err == nil {
		_ = os.Rename(f.Name(), name)
	}
}

// Bind the payload to its key so a misplaced entry is also a miss.
func fileDigest(name string, body []byte) []byte {
	h := sha256.New()
	h.Write([]byte(filepath.Base(name)))
	h.Write(body)
	return h.Sum(nil)
}

// CachedVisit is the shared path for runners whose syntax tree needs no
// language-specific postprocessing while the native tree is still open.
func CachedVisit(config *configuration.Configuration, language, path string, src []byte, adapter LangAdapter) (*pb.File, error) {
	return CachedFile(config, language, path, "", src, func() (*pb.File, error) {
		parsed, err := Parse(adapter, src)
		if err != nil {
			return &pb.File{Path: path, ProgrammingLanguage: language}, err
		}
		defer parsed.Close()
		v := NewVisitor(adapter, path, src)
		v.Visit(parsed.Root)
		file := v.Result()
		file.ProgrammingLanguage = language
		return file, nil
	})
}
