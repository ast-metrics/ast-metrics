package architecture

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/token"
	"sort"
)

// A name change, or grouping x, y int instead of x int, y int, has no
// effect on a Go call. Apply the same rule to nested callbacks.
func goSignature(node ast.Node) (string, bool) {
	// Expanding grouped parameters can multiply deeply nested callbacks.
	// Bound the work before handing the result to the formatter.
	budget := 100000
	ast.Inspect(node, func(n ast.Node) bool {
		if budget <= 0 {
			return false
		}
		budget--
		switch t := n.(type) {
		case *ast.FuncType:
			unnamedFields(t.Params)
			unnamedFields(t.Results)
		case *ast.InterfaceType:
			// The order of named methods does not change the interface.
			sort.SliceStable(t.Methods.List, func(i, j int) bool {
				a, b := t.Methods.List[i].Names, t.Methods.List[j].Names
				if len(a) == 0 || len(b) == 0 {
					return len(a) < len(b)
				}
				return a[0].Name < b[0].Name
			})
		}
		return true
	})
	// Ignore source positions, formatting and comments.
	var buf bytes.Buffer
	if budget <= 0 || format.Node(&buf, token.NewFileSet(), node) != nil {
		return "", false
	}
	return buf.String(), true
}

func unnamedFields(list *ast.FieldList) {
	if list == nil {
		return
	}
	var fields []*ast.Field
	for _, f := range list.List {
		for range max(1, len(f.Names)) {
			fields = append(fields, &ast.Field{Type: f.Type})
		}
	}
	list.List = fields
}
