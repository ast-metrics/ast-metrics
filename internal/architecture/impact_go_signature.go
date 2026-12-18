package architecture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
)

type goSource struct {
	file      string
	positions *token.FileSet
	prefix    string
	exports   declarations
}

func (ds declarations) read(file string, src []byte) bool {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, file, src, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	source := goSource{file, fs, path.Dir(file) + "\x00" + f.Name.Name + "\x00", ds}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !source.function(d) {
				return false
			}
		case *ast.GenDecl:
			if d.Tok == token.TYPE && !source.interfaces(d) {
				return false
			}
		}
	}
	return true
}

func (s goSource) function(d *ast.FuncDecl) bool {
	if !d.Name.IsExported() {
		return true
	}
	d.Body = nil
	if d.Recv == nil {
		return s.add("function", d.Name.Name, d)
	}
	if len(d.Recv.List) != 1 {
		return false
	}
	receiver := d.Recv.List[0]
	base := receiverName(receiver.Type)
	if !ast.IsExported(base) {
		return true
	}
	receiver.Names = nil
	return s.add("method", base+"."+d.Name.Name, d)
}

func (s goSource) interfaces(d *ast.GenDecl) bool {
	for _, spec := range d.Specs {
		t := spec.(*ast.TypeSpec)
		if _, ok := t.Type.(*ast.InterfaceType); ok && t.Name.IsExported() {
			if !s.add("interface", t.Name.Name, t) {
				return false
			}
		}
	}
	return true
}

func (s goSource) add(kind, name string, node ast.Node) bool {
	key := s.prefix + name
	// Build variants can define the same name more than once.
	if _, duplicate := s.exports[key]; duplicate {
		return false
	}
	signature, ok := goSignature(node)
	if !ok {
		return false
	}
	line := s.positions.PositionFor(node.Pos(), false).Line
	s.exports[key] = declaration{
		GoExport:  GoExport{Kind: kind, Name: name, File: s.file, Line: line},
		signature: signature,
	}
	return true
}

func receiverName(expr ast.Expr) string {
	switch t := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return receiverName(t.X)
	case *ast.IndexExpr:
		return receiverName(t.X)
	case *ast.IndexListExpr:
		return receiverName(t.X)
	}
	return ""
}
