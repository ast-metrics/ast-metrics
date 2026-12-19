package codegraph

import (
	"path"
	"slices"
)

// Link unresolved names only within one Go test package. The production
// index stays separate so a test declaration cannot satisfy a source import.
func linkGoTests(graph *Graph, paths []string, files []*goFile) {
	type symbol struct{ directory, pkg, name string }
	declared := map[symbol][]string{}
	for i, file := range files {
		if file == nil {
			continue
		}
		for name := range file.declares {
			key := symbol{path.Dir(paths[i]), file.name, name}
			declared[key] = append(declared[key], paths[i])
		}
	}
	for i, file := range files {
		if file == nil {
			continue
		}
		from := paths[i]
		edges := graph.Imports[from]
		for name := range file.unresolved {
			for _, to := range declared[symbol{path.Dir(from), file.name, name}] {
				if to != from {
					edges = append(edges, to)
				}
			}
		}
		if len(edges) > len(graph.Imports[from]) {
			slices.Sort(edges)
			graph.Imports[from] = slices.Compact(edges)
		}
	}
}

// testHelpersOf lists the other test files a test reaches by the names it uses.
func testHelpersOf(graph *Graph, test string, tests map[string]*goFile) []string {
	seen := map[string]bool{test: true}
	todo := []string{test}
	for i := 0; i < len(todo); i++ {
		for _, to := range graph.Imports[todo[i]] {
			if tests[to] != nil && !seen[to] {
				seen[to] = true
				todo = append(todo, to)
			}
		}
	}
	return todo[1:]
}

// linkWhatHelpersReturn adds the edges a test has without writing them. It calls
// methods on what a helper of another test file hands it, or on the fields of a
// struct declared there, and never names their type. The helper does: among the
// types it names, the files that hold the methods the test calls are kept.
func linkWhatHelpersReturn(graph *Graph, paths []string, files []*goFile, packages map[goKey]*goPackage, of map[string]*goFile, modules *goModules) {
	tests := map[string]*goFile{}
	for i, rel := range paths {
		if files[i] != nil {
			tests[rel] = files[i]
		}
	}
	found := map[string][]string{}
	for rel, test := range tests {
		kept := map[string]bool{}
		for _, at := range testHelpersOf(graph, rel, tests) {
			for pkg, names := range namesUsed(graph, at, tests[at], of, modules) {
				for name := range names {
					packages[pkg].reach(test, name, kept, true)
				}
			}
		}
		for to := range kept {
			found[rel] = append(found[rel], to)
		}
	}
	// Written last: the edges read above are those of each file alone.
	for rel, more := range found {
		edges := append(slices.Clone(graph.Imports[rel]), more...)
		slices.Sort(edges)
		graph.Imports[rel] = slices.Compact(edges)
	}
}

// namesUsed lists, for each production package a test file depends on, the
// names it takes from it.
func namesUsed(graph *Graph, rel string, f *goFile, of map[string]*goFile, modules *goModules) map[goKey]map[string]bool {
	own := goKey{path.Dir(rel), f.name}
	used := map[goKey]map[string]bool{}
	for _, to := range graph.Imports[rel] {
		target := of[to]
		if target == nil {
			continue
		}
		pkg := goKey{path.Dir(to), target.name}
		if used[pkg] != nil {
			continue
		}
		if pkg == own {
			used[pkg] = f.unresolved
			continue
		}
		used[pkg] = map[string]bool{}
		for _, local := range f.localNames(pkg.dir, pkg.name, modules.importPath(pkg.dir)) {
			for name := range f.uses[local] {
				used[pkg][name] = true
			}
		}
	}
	return used
}
