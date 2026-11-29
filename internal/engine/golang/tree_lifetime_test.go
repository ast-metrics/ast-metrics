package golang

import (
	"testing"

	Treesitter "github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A runner hands its tree to the adapter and frees it once the file is read.
// The adapter may outlive that file, so closing the tree must take the root
// back: a node left behind would point into freed memory.
func TestClosingTheTreeTakesTheRootBackFromTheAdapter(t *testing.T) {
	src := []byte("package main\n\nfunc main() {}\n")
	adapter := NewTreeSitterAdapter(src)

	parsed, err := Treesitter.Parse(adapter, src)
	require.NoError(t, err)
	assert.True(t, Treesitter.SameNode(parsed.Root, adapter.root), "the adapter reuses the tree of the runner")

	parsed.Close()
	assert.Nil(t, adapter.root)

	// used again on its own, the adapter parses the source for itself
	root, _ := adapter.ensureRoot(nil)
	require.NotNil(t, root)
	assert.Equal(t, "source_file", root.Kind())
	adapter.SetSource(nil)
}
