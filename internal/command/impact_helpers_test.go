package command

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/stretchr/testify/require"
)

func TestImpactFollowsGoTestHelpersInBothSnapshots(t *testing.T) {
	root := t.TempDir()
	writeIn(t, root, "go.mod", "module example.com/shop\n\ngo 1.22\n")
	writeIn(t, root, "price/price.go", "package price\nfunc Price()int{return 1}\n")
	writeIn(t, root, "checks/helper_test.go", "package checks\nimport \"example.com/shop/price\"\nfunc total()int{return price.Price()}\n")
	writeIn(t, root, "checks/basket_test.go", "package checks\nimport \"testing\"\nfunc TestBasket(t *testing.T){ _=total() }\n")
	inRepository(t, root, "init", "-q", "-b", "main")
	inRepository(t, root, "add", "-A")
	inRepository(t, root, "commit", "-qm", "first")
	cmd := ImpactCommand{Root: root, Files: []string{"price/price.go"}}
	want := []string{"checks/basket_test.go", "checks/helper_test.go", "price/price.go"}
	got := readImpact(t, cmd)
	require.Len(t, got.Tests, 2)
	require.Equal(t, want, got.Tests[1].Path)
	cmd.MaxDepth = 1
	require.Len(t, readImpact(t, cmd).Tests, 1)

	// The base cache may already contain the graph for an architecture report.
	r, err := repo.Open(root)
	require.NoError(t, err)
	sha, err := r.Resolve("HEAD")
	require.NoError(t, err)
	before, err := r.At(sha, "check")
	require.NoError(t, err)
	require.Empty(t, before.Imports["checks/basket_test.go"])
	require.NoError(t, os.Remove(filepath.Join(root, "price/price.go")))
	cmd.Files = nil
	cmd.MaxDepth = 0
	for range 2 {
		got = readImpact(t, cmd)
		require.Len(t, got.Tests, 2)
		require.Equal(t, "base", got.Tests[1].Snapshot)
		require.Equal(t, want, got.Tests[1].Path)
	}
}
