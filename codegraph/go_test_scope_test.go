package codegraph

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImpactNarrowsGoTestsByName(t *testing.T) {
	root := t.TempDir()
	files := write(t, root, map[string]string{
		"go.mod":                "module example.com/shop\n\ngo 1.22\n",
		"cart/total.go":         "package cart\nfunc Total() int{return 1}\n",
		"cart/other.go":         "package cart\nfunc Other() int{return 2}\n",
		"cart/setup.go":         "package cart\nfunc init() {}\n",
		"cart/total_test.go":    "package cart\nimport \"testing\"\nfunc TestTotal(t *testing.T){_=Total()}\n",
		"checkout/cart_test.go": "package checkout\nimport (\"testing\"; \"example.com/shop/cart\")\nfunc TestCart(t *testing.T){_=cart.Total()}\n",
	})
	graph, err := Parse(root, files, Options{TestHelpers: true})
	require.NoError(t, err)
	require.Contains(t, graph.Imports["cart/total_test.go"], "cart/total.go")
	require.Contains(t, graph.Imports["cart/total_test.go"], "cart/setup.go")
	require.Contains(t, graph.Imports["checkout/cart_test.go"], "cart/setup.go")
	for _, file := range []string{"cart/total_test.go", "checkout/cart_test.go"} {
		require.NotContains(t, graph.Imports[file], "cart/other.go")
		require.Contains(t, graph.Imports[file], "cart/total.go")
	}
}

func TestImpactGoTestUsesHelperInSamePackage(t *testing.T) {
	root := t.TempDir()
	files := write(t, root, map[string]string{
		"price.go":       "package shop\nfunc Price()int{return 1}\n",
		"helper_test.go": "package shop\nfunc amount()int{return Price()}\n",
		"price_test.go":  "package shop\nfunc check(){_=amount()}\n",
	})
	graph, err := Parse(root, files, Options{TestHelpers: true})
	require.NoError(t, err)
	expect(t, graph, map[string][]string{"helper_test.go": {"price.go"}, "price_test.go": {"helper_test.go"}})
}

func TestImpactKeepsDynamicRegistrationFromInit(t *testing.T) {
	root := t.TempDir()
	files := write(t, root, map[string]string{
		"go.mod":                "module example.com/shop\n\ngo 1.22\n",
		"payments/registry.go":  "package payments\nvar providers=map[string]func()bool{}\nfunc Charge(key string)bool{return providers[key]()}\n",
		"payments/card.go":      "package payments\nfunc init(){providers[\"card\"]=func()bool{return true}}\n",
		"checkout/card_test.go": "package checkout\nimport (\"testing\"; \"example.com/shop/payments\")\nfunc TestCard(t *testing.T){_=payments.Charge(\"card\")}\n",
	})
	graph, err := Parse(root, files, Options{TestHelpers: true})
	require.NoError(t, err)
	expect(t, graph, map[string][]string{"checkout/card_test.go": {"payments/card.go", "payments/registry.go"}})
}

func TestImpactFollowsWhatATestHelperReturns(t *testing.T) {
	root := t.TempDir()
	files := write(t, root, map[string]string{
		"go.mod":                "module example.com/shop\n\ngo 1.22\n",
		"cart/cart.go":          "package cart\ntype Cart struct{}\nfunc New() *Cart{return &Cart{}}\n",
		"cart/sum.go":           "package cart\nfunc(c *Cart) Sum() int{return 1}\n",
		"cart/clear.go":         "package cart\nfunc(c *Cart) Clear(){}\n",
		"cart/helper_test.go":   "package cart\nfunc fixture() *Cart{return New()}\ntype suite struct{c *Cart}\n",
		"cart/sum_test.go":      "package cart\nfunc check(){_=fixture().Sum()}\n",
		"cart/suite_test.go":    "package cart\nfunc checkSuite(s suite){_=s.c.Sum()}\n",
		"cart/outside_test.go":  "package cart_test\nimport \"example.com/shop/cart\"\nfunc other() *cart.Cart{return cart.New()}\n",
		"cart/external_test.go": "package cart_test\nfunc checkOther(){_=other().Sum()}\n",
	})
	graph, err := Parse(root, files, Options{TestHelpers: true})
	require.NoError(t, err)
	for _, test := range []string{"cart/sum_test.go", "cart/suite_test.go", "cart/external_test.go"} {
		require.Contains(t, graph.Imports[test], "cart/sum.go", test)
	}
	// An external test package keeps every file of the one it sits beside.
	for _, test := range []string{"cart/sum_test.go", "cart/suite_test.go"} {
		require.NotContains(t, graph.Imports[test], "cart/clear.go", test)
	}
}
