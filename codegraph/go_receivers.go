package codegraph

import "go/ast"

// Follow the object binding, so a local variable shadowing the receiver
// does not attach an unrelated selector to it.
func (f *goFile) recordLocalMethod(sel *ast.SelectorExpr) {
	x, ok := ast.Unparen(sel.X).(*ast.Ident)
	if !ok || x.Obj == nil {
		return
	}
	var written ast.Expr
	switch decl := x.Obj.Decl.(type) {
	case *ast.Field:
		written = decl.Type
	case *ast.ValueSpec:
		written = decl.Type
		if written == nil {
			for i, name := range decl.Names {
				if name.Obj == x.Obj && i < len(decl.Values) {
					written = madeType(decl.Values[i])
				}
			}
		}
	case *ast.AssignStmt:
		for i, left := range decl.Lhs {
			if name, ok := left.(*ast.Ident); ok && name.Obj == x.Obj && len(decl.Lhs) == len(decl.Rhs) {
				written = madeType(decl.Rhs[i])
			}
		}
	}
	if written == nil {
		return
	}
	typ := ast.Unparen(written)
	if ptr, ok := typ.(*ast.StarExpr); ok {
		typ = ast.Unparen(ptr.X)
	}
	switch typ.(type) {
	case *ast.Ident, *ast.IndexExpr, *ast.IndexListExpr:
	default:
		return
	}
	receiver := typeName(typ)
	// A type parameter can take the name of a type of the package.
	if !namesType(typ) {
		return
	}
	if !f.declares[receiver] {
		return
	}
	if f.localMethods == nil {
		f.localMethods = map[methodRef]bool{}
	}
	f.localMethods[methodRef{receiver, sel.Sel.Name}] = true
}

// madeType returns the type a value is built with: T{}, &T{} or new(T). Nil
// for anything else, whose type is not written where the value is.
func madeType(value ast.Expr) ast.Expr {
	switch v := ast.Unparen(value).(type) {
	case *ast.CompositeLit:
		return v.Type
	case *ast.UnaryExpr:
		return madeType(v.X)
	case *ast.CallExpr:
		if fn, ok := v.Fun.(*ast.Ident); ok && fn.Name == "new" && fn.Obj == nil && len(v.Args) == 1 {
			return v.Args[0]
		}
	}
	return nil
}

func namesType(expr ast.Expr) bool {
	switch t := expr.(type) {
	case *ast.IndexExpr:
		return namesType(t.X)
	case *ast.IndexListExpr:
		return namesType(t.X)
	case *ast.Ident:
		if t.Obj == nil {
			return true
		}
		_, ok := t.Obj.Decl.(*ast.TypeSpec)
		return ok
	}
	return false
}
