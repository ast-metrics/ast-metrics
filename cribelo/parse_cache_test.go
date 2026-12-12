package cribelo

import (
	"os"
	"path/filepath"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func cacheEntries(t *testing.T, root string) int {
	t.Helper()
	count := 0
	filepath.WalkDir(filepath.Join(root, ".git", "cribelo", "parsed"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() != "swept" {
			count++
		}
		return nil
	})
	return count
}

func TestParseTreeReadsBackWhatItParsed(t *testing.T) {
	root := initRepo(t)
	put(t, root, "go.mod", "module example.com/app\n\ngo 1.22\n")
	put(t, root, "svc/a.go", simpleProcess)
	put(t, root, "svc/b.go", complexProcess)
	put(t, root, "README.md", "# app\n")
	tree := []string{"go.mod", "svc/a.go", "svc/b.go", "README.md"}

	SetParseCache(false)
	plain, err := parseTree(root, tree)
	require.NoError(t, err)
	assert.Equal(t, 0, cacheEntries(t, root), "nothing is kept when the cache is off")

	SetParseCache(true)
	defer SetParseCache(true)
	cold, err := parseTree(root, tree)
	require.NoError(t, err)
	assert.Equal(t, 2, cacheEntries(t, root))
	warm, err := parseTree(root, tree)
	require.NoError(t, err)

	require.Len(t, warm.All, 2)
	for i := range plain.All {
		assert.True(t, proto.Equal(plain.All[i], cold.All[i]), "cold: %s", plain.All[i].Path)
		assert.True(t, proto.Equal(plain.All[i], warm.All[i]), "warm: %s", plain.All[i].Path)
	}
	assert.Equal(t, filepath.Join(root, "svc", "a.go"), warm.Files["svc/a.go"].Path)

	// A file that changes is parsed again, the other is read back.
	put(t, root, "svc/a.go", complexProcess)
	_, err = parseTree(root, tree)
	require.NoError(t, err)
	assert.Equal(t, 3, cacheEntries(t, root))

	// A manifest that changes names the packages anew: everything is parsed again.
	put(t, root, "go.mod", "module example.com/other\n\ngo 1.22\n")
	renamed, err := parseTree(root, tree)
	require.NoError(t, err)
	assert.Equal(t, 5, cacheEntries(t, root))
	assert.False(t, proto.Equal(warm.Files["svc/b.go"], renamed.Files["svc/b.go"]), "the package is named after the module")
}

func TestParseTreeWithoutGitKeepsNothing(t *testing.T) {
	root := t.TempDir()
	put(t, root, "svc/a.go", simpleProcess)
	parsed, err := parseTree(root, []string{"svc/a.go"})
	require.NoError(t, err)
	require.Len(t, parsed.All, 1)
	_, err = os.Stat(filepath.Join(root, ".git"))
	assert.True(t, os.IsNotExist(err))
}

func TestSlimDropsWhatAPlanNeverReads(t *testing.T) {
	inner := &pb.StmtFunction{
		Name:      &pb.Name{Short: "inner"},
		Operators: []*pb.StmtOperator{{Name: "+"}},
		Operands:  []*pb.StmtOperand{{Name: "x"}},
		Stmts: &pb.Stmts{
			StmtExternalDependencies: []*pb.StmtExternalDependency{
				{ClassName: "User", Namespace: "Shop", From: "Shop.Cart.inner"},
				{ClassName: "Order"},
				{ClassName: "User", Namespace: "Shop", From: "Shop.Cart.inner"},
				{ClassName: "User"},
			},
			StmtDecisionIf: []*pb.StmtDecisionIf{{Stmts: &pb.Stmts{StmtExternalDependencies: []*pb.StmtExternalDependency{{ClassName: "Order", From: "Shop.Cart.inner"}}}}},
		},
	}
	file := &pb.File{Path: "cart.cs", Stmts: &pb.Stmts{
		StmtExternalDependencies: []*pb.StmtExternalDependency{{Namespace: "System", From: "cart.cs"}},
		StmtNamespace: []*pb.StmtNamespace{{Name: &pb.Name{Short: "Shop"}, Stmts: &pb.Stmts{
			StmtClass: []*pb.StmtClass{{Name: &pb.Name{Short: "Cart"}, Stmts: &pb.Stmts{StmtFunction: []*pb.StmtFunction{inner}}}},
		}}},
	}}
	slim(file)
	slim(nil)

	assert.Empty(t, inner.Operators)
	assert.Empty(t, inner.Operands)
	assert.Equal(t, "inner", inner.Name.Short, "what a plan reads stays")
	dependency := inner.Stmts.StmtExternalDependencies[0]
	assert.Equal(t, "", dependency.From)
	assert.Equal(t, "User", dependency.ClassName)
	assert.Equal(t, "Shop", dependency.Namespace)
	written := []string{}
	for _, d := range inner.Stmts.StmtExternalDependencies {
		written = append(written, d.Namespace+"/"+d.ClassName)
	}
	assert.Equal(t, []string{"Shop/User", "/Order", "/User"}, written, "a scope names a dependency once, in the order written")
	assert.Equal(t, "", inner.Stmts.StmtDecisionIf[0].Stmts.StmtExternalDependencies[0].From, "at every depth")
	assert.Equal(t, "", file.Stmts.StmtExternalDependencies[0].From)
	assert.Equal(t, "System", file.Stmts.StmtExternalDependencies[0].Namespace)
}
