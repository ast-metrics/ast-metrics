package codegraph

import "testing"

func TestGoFindsMethodsWhenTheReceiverTypeIsDefinedInTheCaller(t *testing.T) {
	graph := imports(t, map[string]string{
		"go.mod":        "module example.com/shop\n\ngo 1.22\n",
		"cart/cart.go":  "package cart\ntype Cart struct{}\nfunc(c *Cart) Sum() int {return c.total()}\n",
		"cart/total.go": "package cart\nfunc(c *Cart) total() int {return 1}\n",
		"cart/other.go": "package cart\nfunc(c *Cart) clear(){}\n",
	})
	expect(t, graph, map[string][]string{"cart/cart.go": {"cart/total.go"}})
}

func TestGoDoesNotAttributeAShadowedSelectorToTheReceiver(t *testing.T) {
	graph := imports(t, map[string]string{
		"go.mod":        "module example.com/shop\n\ngo 1.22\n",
		"cart/cart.go":  "package cart\ntype Cart struct{}\nfunc(c *Cart) Sum() int {if c:=struct{total int}{1}; c.total>0{return c.total};return 0}\n",
		"cart/total.go": "package cart\nfunc(c *Cart) total() int {return 1}\n",
	})
	expect(t, graph, map[string][]string{"cart/cart.go": nil})
}

func TestGoFollowsMethodsOfLocalVariables(t *testing.T) {
	for _, body := range []string{"c := &Cart{}; return c.total()", "var c Cart; return c.total()", "c := new(Cart); return c.total()", "var c = Cart{}; return c.total()"} {
		graph := imports(t, map[string]string{
			"go.mod":        "module example.com/shop\n\ngo 1.22\n",
			"cart/cart.go":  "package cart\ntype Cart struct{}\nfunc Sum() int {" + body + "}\n",
			"cart/total.go": "package cart\nfunc(c *Cart) total() int {return 1}\n",
			"cart/other.go": "package cart\nfunc(c *Cart) clear(){}\n",
		})
		expect(t, graph, map[string][]string{"cart/cart.go": {"cart/total.go"}})
	}
}

func TestGoDoesNotMistakeATypeParameterForAType(t *testing.T) {
	graph := imports(t, map[string]string{
		"go.mod":        "module example.com/shop\n\ngo 1.22\n",
		"cart/gen.go":   "package cart\ntype T struct{}\nfunc F[T interface{ total() int }](c T) int {return c.total()}\n",
		"cart/total.go": "package cart\nfunc(c T) total() int {return 1}\n",
	})
	expect(t, graph, map[string][]string{"cart/gen.go": nil})
}
