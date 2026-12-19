package architecture

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImpactOfADirectorySuggestsItsOwnTests(t *testing.T) {
	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/shop\n")
	write(t, root, "store/cart.go", "package store\n\nfunc Cart() int { return 1 }\n")
	write(t, root, "store/cart_test.go", "package store\n\nfunc use() { Cart() }\n")
	write(t, root, "api/api.go", "package api\n\nimport \"example.com/shop/store\"\n\nfunc Show() int { return store.Cart() }\n")
	write(t, root, "docs/readme.md", "hello\n")

	got, err := FileImpact(root, []string{"store"}, "", 0, false)
	require.NoError(t, err)
	require.Equal(t, []string{"store/cart.go"}, got.Targets)
	require.Len(t, got.Tests, 1)
	require.Equal(t, "store/cart_test.go", got.Tests[0].File)
	require.Len(t, got.Direct, 1)
	require.Equal(t, "api/api.go", got.Direct[0].File)

	_, err = FileImpact(root, []string{"docs"}, "", 0, false)
	require.ErrorContains(t, err, "no supported source file in docs")
	_, err = FileImpact(root, []string{"gone.go"}, "", 0, false)
	require.ErrorContains(t, err, "gone.go does not exist")
}
