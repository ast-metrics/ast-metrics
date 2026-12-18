package architecture

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/stretchr/testify/require"
)

func TestImpactOrdersExistingTestPaths(t *testing.T) {
	g := &codegraph.Graph{
		Files: []codegraph.File{
			{Path: "a.go"}, {Path: "price.go"}, {Path: "adapter.go"},
			{Path: "a_test.go", Test: true}, {Path: "aaa_test.go", Test: true},
			{Path: "price_test.go", Test: true}, {Path: "missing_test.go", Test: true},
			{Path: "indirect_test.go", Test: true},
		},
		Imports: map[string][]string{
			"price_test.go":    {"a.go", "price.go"},
			"aaa_test.go":      {"price.go"},
			"a_test.go":        {"a.go"},
			"adapter.go":       {"a.go"},
			"indirect_test.go": {"adapter.go"},
		},
	}
	got := traceImpact(g, nil, []string{"price.go", "a.go", "missing.go"}, 0)
	require.Len(t, got.Tests, 4)
	require.Equal(t, []string{"a_test.go", "a.go"}, got.Tests[0].Path)
	require.Equal(t, []string{"price_test.go", "price.go"}, got.Tests[1].Path)
	require.Equal(t, "aaa_test.go", got.Tests[2].File)
	require.Equal(t, "indirect_test.go", got.Tests[3].File)
	require.Equal(t, got, traceImpact(g, nil, []string{"a.go", "missing.go", "price.go"}, 0))
}

func TestCompanionTestNames(t *testing.T) {
	for test, source := range map[string]string{
		"lib/cart_test.go": "lib/cart.go",
		"cart.spec.ts":     "cart.ts",
		"cart.test.tsx":    "cart.tsx",
		"test_cart.py":     "cart.py",
		"CartTest.java":    "Cart.java",
		"CartTests.cs":     "Cart.cs",
		"cart_spec.rb":     "cart.rb",
	} {
		require.True(t, companionTest(test, source), test)
	}
	require.False(t, companionTest("pkg/cart_test.go", "other/cart.go"))
	require.False(t, companionTest("some_cart_test.go", "cart.go"))
}

func TestImpactPrefersSpecificImportOverNaming(t *testing.T) {
	prior := impactParent{next: "other.go", depth: 1}
	require.False(t, prior.prefer("price_test.go", "price.go", 1, true))
	require.False(t, prior.prefer("price_test.go", "price.go", 0, false))
}
