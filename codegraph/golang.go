package codegraph

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
)

// goLanguage is how the Go engine names its files.
const goLanguage = "Golang"

// An import of Go names a package, and a package is a directory: read as it
// is written, a file depends on every file of the packages it imports, and
// on none of its own package, which it uses without importing anything.
// Both are wrong for whoever asks what a change to one file reaches.
//
// refineGo reads each file again with the parser of Go itself and keeps, of
// the files of a package, those that declare what the file names: pkg.Name
// is the file of pkg that declares Name, and a name the file does not
// declare is another file of its own package. A type brings the files that
// hold its methods, and a function those of the types it returns, since the
// methods of a value are called without naming its type. When a name
// cannot be placed, the whole package stays: an edge too many rather than
// one too few.
func refineGo(root string, graph *Graph, testHelpers bool) {
	var paths, tests []string
	for _, f := range graph.Files {
		if f.Language == goLanguage && !f.Test && !strings.HasSuffix(f.Path, "_test.go") {
			paths = append(paths, f.Path)
		} else if testHelpers && f.Language == goLanguage && strings.HasSuffix(f.Path, "_test.go") {
			tests = append(tests, f.Path)
		}
	}
	production := len(paths)
	paths = append(paths, tests...)
	if len(paths) == 0 {
		return
	}
	read := make([]*goFile, len(paths))
	jobs := make(chan int, 64)
	var wg sync.WaitGroup
	for w := 0; w < runtime.NumCPU(); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				read[i] = readGo(filepath.Join(root, filepath.FromSlash(paths[i])))
			}
		}()
	}
	for i := range paths {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	if len(tests) > 0 {
		linkGoTests(graph, tests, read[production:])
	}

	// The packages: the files of a directory that say the same name.
	type key struct{ dir, name string }
	packages := map[key]*goPackage{}
	of := map[string]*goFile{}
	// Resolve test references against production declarations, never the reverse.
	for i, rel := range paths[:production] {
		f := read[i]
		if f == nil {
			continue
		}
		of[rel] = f
		k := key{path.Dir(rel), f.name}
		p := packages[k]
		if p == nil {
			p = &goPackage{declares: map[string][]string{}, methods: map[string][]goMethods{}, returns: map[string][]string{}}
			packages[k] = p
		}
		p.files = append(p.files, rel)
		for name := range f.declares {
			p.declares[name] = append(p.declares[name], rel)
		}
		for name, methods := range f.methods {
			p.methods[name] = append(p.methods[name], goMethods{rel, methods})
		}
		for name, types := range f.returns {
			p.returns[name] = append(p.returns[name], types...)
		}
	}
	// What a name brings to a file: the files that declare it, and those
	// that hold a method the file calls of the type it is, or of the types
	// it returns. A method is called by its name: the files of a type
	// whose methods the file never names are left out. With methodsOnly, the
	// files that declare are left out too.
	reach := func(f *goFile, p *goPackage, name string, into map[string]bool, methodsOnly bool) bool {
		files := p.declares[name]
		if len(files) == 0 {
			return false
		}
		// From the name to everything the file can reach through it: what
		// it returns, and what the methods the file calls return.
		reached, todo := map[string]bool{name: true}, []string{name}
		for len(todo) > 0 {
			at := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if !methodsOnly {
				for _, file := range p.declares[at] {
					into[file] = true
				}
			}
			next := append([]string{}, p.returns[at]...)
			for _, held := range p.methods[at] {
				for method := range held.names {
					if f.selects[method] {
						into[held.file] = true
						next = append(next, p.returns[at+"."+method]...)
					}
				}
			}
			for _, to := range next {
				if !reached[to] {
					reached[to] = true
					todo = append(todo, to)
				}
			}
		}
		return true
	}
	bring := func(f *goFile, p *goPackage, name string, into map[string]bool) bool {
		return reach(f, p, name, into, false)
	}

	modules := &goModules{root: root, found: map[string]string{}}
	for i, rel := range paths {
		f := read[i]
		if f == nil || (i >= production && f.partial) {
			continue
		}
		dir := path.Dir(rel)
		kept := map[string]bool{}
		// The files of other packages the import list led to, by directory.
		others := map[string][]string{}
		for _, to := range graph.Imports[rel] {
			// The initial resolver may have linked a test to every file
			// of its package. Rebuild those edges from the names below.
			// Preserve side effects, test helpers and incomplete parses.
			if target := of[to]; i >= production && target != nil {
				if target.partial || target.declares["init"] {
					kept[to] = true
				}
				if path.Dir(to) == dir && target.name == f.name {
					continue
				}
			}
			if of[to] == nil || path.Dir(to) == dir {
				kept[to] = true
				continue
			}
			others[path.Dir(to)] = append(others[path.Dir(to)], to)
		}
		for target, files := range others {
			p := packages[key{target, of[files[0]].name}]
			locals := f.localNames(target, of[files[0]].name, modules.importPath(target))
			needed := map[string]bool{}
			placed := false
			for _, local := range locals {
				placed = placed || len(f.uses[local]) > 0
			}
			for _, local := range locals {
				for name := range f.uses[local] {
					if placed && !bring(f, p, name, needed) {
						placed = false
					}
				}
			}
			if !placed {
				graph.markGoPackageImport(rel, target)
				for _, to := range files {
					kept[to] = true
				}
				continue
			}
			for to := range needed {
				kept[to] = true
			}
		}
		// Its own package: the names it uses and does not declare.
		if own := packages[key{dir, f.name}]; own != nil {
			// A receiver type declared in this file is already resolved by
			// go/parser. Its methods may still live in another file.
			for ref := range f.localMethods {
				for _, held := range own.methods[ref.receiver] {
					if held.names[ref.name] {
						kept[held.file] = true
					}
				}
			}
			for name := range f.unresolved {
				bring(f, own, name, kept)
			}
		}
		delete(kept, rel)
		if len(kept) == 0 {
			delete(graph.Imports, rel)
			continue
		}
		targets := make([]string, 0, len(kept))
		for to := range kept {
			targets = append(targets, to)
		}
		sort.Strings(targets)
		graph.Imports[rel] = targets
	}

	// A test calls methods on what a helper of another test file hands it, or
	// on the fields of a struct declared there, and never writes their type.
	// The helper does: among the types it names, the methods the test calls.
	testAt := map[string]*goFile{}
	for i, rel := range paths[production:] {
		if f := read[production+i]; f != nil {
			testAt[rel] = f
		}
	}
	found := map[string][]string{}
	for _, rel := range paths[production:] {
		f := testAt[rel]
		if f == nil {
			continue
		}
		dir := path.Dir(rel)
		kept := map[string]bool{}
		for _, at := range testHelpersOf(graph, rel, testAt) {
			helper := testAt[at]
			if own := packages[key{dir, helper.name}]; own != nil {
				for name := range helper.unresolved {
					reach(f, own, name, kept, true)
				}
			}
			seen := map[key]bool{}
			for _, to := range graph.Imports[at] {
				target := of[to]
				if target == nil {
					continue
				}
				k := key{path.Dir(to), target.name}
				if seen[k] || k == (key{dir, helper.name}) {
					continue
				}
				seen[k] = true
				for _, local := range helper.localNames(k.dir, k.name, modules.importPath(k.dir)) {
					for name := range helper.uses[local] {
						reach(f, packages[k], name, kept, true)
					}
				}
			}
		}
		for to := range kept {
			found[rel] = append(found[rel], to)
		}
	}
	// Written last: the edges read above are those of each file alone.
	for rel, more := range found {
		edges := append(append([]string{}, graph.Imports[rel]...), more...)
		sort.Strings(edges)
		graph.Imports[rel] = slices.Compact(edges)
	}
}

type goPackage struct {
	files []string
	// declares names the files that declare a name at the top of the
	// package, and returns the types of the package a function gives back.
	declares, returns map[string][]string
	// methods names, for a type, the files that hold methods of it.
	methods map[string][]goMethods
}

// goMethods are the methods of a type a file holds.
type goMethods struct {
	file  string
	names map[string]bool
}

type methodRef struct{ receiver, name string }

type goFile struct {
	partial      bool
	localMethods map[methodRef]bool
	name         string
	// imports are the packages the file imports: the path of each, and
	// the name the file gives it, empty when it gives none.
	imports []goImport
	// declares are the names the file declares at the top, methods the
	// methods it holds by the type they are of, returns the types its
	// functions return, and selects every name it writes after a dot.
	declares, selects map[string]bool
	methods           map[string]map[string]bool
	returns           map[string][]string
	// uses are the names taken from each package, by its local name, and
	// unresolved the names used that the file does not declare.
	uses       map[string]map[string]bool
	unresolved map[string]bool
}

// goImport is an import of a file.
type goImport struct{ path, local string }

// localNames tells the names under which the file knows the package of a
// directory: those it gave it, or the package's own. A file can import a
// package twice, under two names. Nil when the import cannot be told, or
// brings no name to follow (`_`, `.`).
//
// exact is the import path of the directory, known when a go.mod was
// found above it: only an import of that path is the package. Without
// it, the import whose path ends most like the directory is.
func (f *goFile) localNames(dir, name, exact string) []string {
	// How well an import path names the directory: by the segments they
	// end with in common. The package at the root of a module has no
	// directory to compare: its import path ends with its own name, or
	// with the name and a version (example.com/chi/v5).
	fits := func(importPath string) int {
		if exact != "" {
			if importPath == exact {
				return 1
			}
			return 0
		}
		if dir == "." {
			base := path.Base(importPath)
			if len(base) > 1 && base[0] == 'v' && strings.Trim(base[1:], "0123456789") == "" {
				base = path.Base(path.Dir(importPath))
			}
			if base == name || strings.TrimPrefix(base, "go-") == name {
				return 1
			}
			return 0
		}
		return commonTail(importPath, dir)
	}
	best := 0
	for _, i := range f.imports {
		if n := fits(i.path); n > best {
			best = n
		}
	}
	if best == 0 {
		return nil
	}
	var names []string
	paths := map[string]bool{}
	for _, i := range f.imports {
		if fits(i.path) != best {
			continue
		}
		paths[i.path] = true
		switch i.local {
		case "_", ".":
			return nil
		case "":
			names = append(names, name)
		default:
			names = append(names, i.local)
		}
	}
	// Two paths that fit as well, and nothing to tell which is the
	// directory: the package is kept whole.
	if len(paths) > 1 {
		return nil
	}
	return names
}

// goModules finds the import path of a directory from the go.mod above it.
type goModules struct {
	root string
	// module path by the directory of its go.mod; empty when none is there
	found map[string]string
}

// importPath returns the import path of a directory of the project, empty
// when no go.mod says it.
func (g *goModules) importPath(dir string) string {
	for at := dir; ; at = path.Dir(at) {
		module, seen := g.found[at]
		if !seen {
			module = moduleOf(filepath.Join(g.root, filepath.FromSlash(at), "go.mod"))
			g.found[at] = module
		}
		if module != "" {
			if at == dir {
				return module
			}
			if at == "." {
				return module + "/" + dir
			}
			return module + "/" + strings.TrimPrefix(dir, at+"/")
		}
		if at == "." || at == "/" || at == "" {
			return ""
		}
	}
}

// moduleOf reads the module path a go.mod declares.
func moduleOf(file string) string {
	content, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(content), "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module"); ok && (strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t")) {
			return strings.Trim(strings.TrimSpace(rest), "\"`")
		}
	}
	return ""
}

// commonTail counts the segments two paths end with in common.
func commonTail(a, b string) int {
	x, y := strings.Split(a, "/"), strings.Split(b, "/")
	n := 0
	for n < len(x) && n < len(y) && x[len(x)-1-n] == y[len(y)-1-n] {
		n++
	}
	return n
}

// readGo parses a Go file and keeps what its dependencies are read from.
// Nil when the file cannot be parsed.
func readGo(abs string) *goFile {
	fset := token.NewFileSet()
	// The parser resolves the names a file declares itself: what is left
	// unresolved is declared elsewhere.
	tree, err := parser.ParseFile(fset, abs, nil, 0)
	if tree == nil || err != nil && len(tree.Decls) == 0 {
		return nil
	}
	f := &goFile{partial: err != nil, name: tree.Name.Name, declares: map[string]bool{}, selects: map[string]bool{}, methods: map[string]map[string]bool{}, returns: map[string][]string{}, uses: map[string]map[string]bool{}, unresolved: map[string]bool{}}
	for _, spec := range tree.Imports {
		importPath := strings.Trim(spec.Path.Value, "`\"")
		local := ""
		if spec.Name != nil {
			local = spec.Name.Name
		}
		f.imports = append(f.imports, goImport{importPath, local})
	}
	for _, decl := range tree.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv != nil {
				for _, field := range d.Recv.List {
					if name := typeName(field.Type); name != "" {
						if f.methods[name] == nil {
							f.methods[name] = map[string]bool{}
						}
						f.methods[name][d.Name.Name] = true
						// What the method gives back is reached through it.
						if d.Type.Results != nil {
							for _, result := range d.Type.Results.List {
								if returned := typeName(result.Type); returned != "" {
									f.returns[name+"."+d.Name.Name] = append(f.returns[name+"."+d.Name.Name], returned)
								}
							}
						}
					}
				}
				continue
			}
			f.declares[d.Name.Name] = true
			if d.Type.Results != nil {
				for _, field := range d.Type.Results.List {
					if name := typeName(field.Type); name != "" {
						f.returns[d.Name.Name] = append(f.returns[d.Name.Name], name)
					}
				}
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					f.declares[s.Name.Name] = true
				case *ast.ValueSpec:
					for i, name := range s.Names {
						f.declares[name.Name] = true
						// The type of a variable: the one it is given, or
						// the one of the value it is made from.
						of := typeName(s.Type)
						if of == "" && i < len(s.Values) {
							of = valueType(s.Values[i])
						}
						if of != "" {
							f.returns[name.Name] = append(f.returns[name.Name], of)
						}
					}
				}
			}
		}
	}
	for _, ident := range tree.Unresolved {
		f.unresolved[ident.Name] = true
	}
	ast.Inspect(tree, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			f.selects[sel.Sel.Name] = true
			f.recordLocalMethod(sel)
			// pkg.Name: the name before the dot is no variable of the file.
			if x, ok := sel.X.(*ast.Ident); ok && x.Obj == nil {
				if f.uses[x.Name] == nil {
					f.uses[x.Name] = map[string]bool{}
				}
				f.uses[x.Name][sel.Sel.Name] = true
			}
		}
		return true
	})
	return f
}

// valueType names the type of a value when it is written in it: T{},
// &T{}, new(T), or the function it comes from, whose results say it.
func valueType(expr ast.Expr) string {
	switch v := expr.(type) {
	case *ast.CompositeLit:
		return typeName(v.Type)
	case *ast.UnaryExpr:
		return valueType(v.X)
	case *ast.ParenExpr:
		return valueType(v.X)
	case *ast.CallExpr:
		if fn, ok := v.Fun.(*ast.Ident); ok {
			if fn.Name == "new" && len(v.Args) == 1 {
				return typeName(v.Args[0])
			}
			return fn.Name
		}
	}
	return ""
}

// typeName returns the name of the type of the package an expression
// writes: T for T, *T, []T, T[K]. Empty for a type of another package.
func typeName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.StarExpr:
		return typeName(t.X)
	case *ast.ArrayType:
		return typeName(t.Elt)
	case *ast.IndexExpr:
		return typeName(t.X)
	case *ast.IndexListExpr:
		return typeName(t.X)
	case *ast.ParenExpr:
		return typeName(t.X)
	}
	return ""
}

func (g *Graph) markGoPackageImport(rel, target string) {
	if g.GoPackageImports == nil {
		g.GoPackageImports = map[string]map[string]bool{}
	}
	if g.GoPackageImports[rel] == nil {
		g.GoPackageImports[rel] = map[string]bool{}
	}
	g.GoPackageImports[rel][target] = true
}
