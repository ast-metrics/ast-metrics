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
