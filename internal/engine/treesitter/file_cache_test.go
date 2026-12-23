package treesitter

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

func TestCachedFileRestoresSharedDeclarations(t *testing.T) {
	config := &configuration.Configuration{ReviewCacheDir: t.TempDir()}
	calls := 0
	load := func(path, language, context, source string) *pb.File {
		file, err := CachedFile(config, language, path, context, []byte(source), func() (*pb.File, error) {
			calls++
			method := &pb.StmtFunction{Name: &pb.Name{Short: "f"}}
			class := &pb.StmtClass{Stmts: &pb.Stmts{StmtFunction: []*pb.StmtFunction{method}}}
			ns := &pb.StmtNamespace{Stmts: &pb.Stmts{StmtClass: []*pb.StmtClass{class}, StmtFunction: []*pb.StmtFunction{method}}}
			return &pb.File{Path: path, ProgrammingLanguage: language, Stmts: &pb.Stmts{StmtClass: []*pb.StmtClass{class}, StmtNamespace: []*pb.StmtNamespace{ns}}}, nil
		})
		require.NoError(t, err)
		require.Equal(t, path, file.Path)
		ns := file.Stmts.StmtNamespace[0].Stmts
		require.Same(t, file.Stmts.StmtClass[0], ns.StmtClass[0])
		require.Same(t, file.Stmts.StmtClass[0].Stmts.StmtFunction[0], ns.StmtFunction[0])
		return file
	}
	load("head/x.go", "Go", "pkg", "code").Stmts.StmtClass[0].Stmts.StmtFunction[0].Name.Short = "changed"
	base := load("base/x.go", "Go", "pkg", "code")
	require.Equal(t, "f", base.Stmts.StmtNamespace[0].Stmts.StmtFunction[0].Name.Short)
	require.Equal(t, 1, calls)
	entries, err := os.ReadDir(config.ReviewCacheDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	path := filepath.Join(config.ReviewCacheDir, entries[0].Name())
	payload, err := os.ReadFile(path)
	require.NoError(t, err)
	payload[len(payload)-1] ^= 1
	require.NoError(t, os.WriteFile(path, payload, 0600))
	load("head/x.go", "Go", "pkg", "code")
	load("head/x.go", "Go", "pkg", "code")
	require.Equal(t, 2, calls)
	load("head/y.go", "Go", "pkg", "code")
	load("head/x.go", "Go", "other", "code")
	load("head/x.go", "Go", "pkg", "edit")
	load("head/x.go", "other", "pkg", "code")
	require.Equal(t, 6, calls)
	config.ReviewCacheDir = path // a regular file, unusable as a directory
	load("head/x.go", "Go", "pkg", "code")
	require.Equal(t, 7, calls)
}

func TestConcurrentCacheReadersOwnTheirFiles(t *testing.T) {
	config := &configuration.Configuration{ReviewCacheDir: t.TempDir()}
	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			f, err := CachedFile(config, "Go", "same.go", "", []byte("same"), func() (*pb.File, error) {
				return &pb.File{ProgrammingLanguage: "Go", Stmts: &pb.Stmts{}}, nil
			})
			if err != nil || f.Stmts == nil {
				t.Errorf("cache read: %v", err)
				return
			}
			f.Stmts.Analyze = &pb.Analyze{}
		})
	}
	wg.Wait()
	entries, err := os.ReadDir(config.ReviewCacheDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}
