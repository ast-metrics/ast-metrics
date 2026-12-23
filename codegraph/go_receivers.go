package codegraph

import "go/ast"

// Follow the object binding, so a local variable shadowing the receiver
// does not attach an unrelated selector to it.
func (f *goFile) recordLocalMethod(sel *ast.SelectorExpr) {
	x, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok || x.Obj == nil {
		return
	}
	field, ok := x.Obj.Decl.(*ast.Field)
	if !ok {
		return
	}
	typ := ast.Unparen(field.Type)
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ast.Unparen(ptr.X)
	}
	switch typ.(type) {
	case *ast.Ident, *ast.IndexExpr, *ast.IndexListExpr:
	default:
		return
	}
	receiver := typeName(typ)
	if !f.declares[receiver] {
		return
	}
	if f.localMethods == nil {
		f.localMethods = map[methodRef]bool{}
	}
	f.localMethods[methodRef{receiver, sel.Sel.Name}] = true
}
