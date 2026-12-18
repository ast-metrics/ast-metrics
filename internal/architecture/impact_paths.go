package architecture

import (
	"path"
	"sort"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

func traceImpact(head, previous *codegraph.Graph, targets []string, depth int) *Impact {
	out := &Impact{MaxDepth: depth, Targets: []string{}, Skipped: []string{}, Direct: []ImpactPath{}, Indirect: []ImpactPath{}, Tests: []ImpactPath{}}
	current := map[string]bool{}
	known := map[string]bool{}
	for _, file := range head.Files {
		current[file.Path] = file.Test
		known[file.Path] = true
	}
	if previous != nil {
		for _, file := range previous.Files {
			known[file.Path] = true
		}
	}
	out.selectTargets(targets, known)
	paths := map[string]ImpactPath{}
	collectPaths(paths, current, head, impactParents(head, out.Targets, depth), "working")
	if previous != nil {
		collectPaths(paths, current, previous, impactParents(previous, out.Targets, depth), "base")
	}
	out.groupPaths(paths, current)
	return out
}

func (out *Impact) selectTargets(targets []string, known map[string]bool) {
	seen := map[string]bool{}
	for _, target := range targets {
		if seen[target] {
			continue
		}
		seen[target] = true
		if known[target] {
			out.Targets = append(out.Targets, target)
		} else {
			out.Skipped = append(out.Skipped, target)
		}
	}
	sort.Strings(out.Targets)
	sort.Strings(out.Skipped)
}

func collectPaths(paths map[string]ImpactPath, current map[string]bool, graph *codegraph.Graph, parents map[string]impactParent, snapshot string) {
	for file, step := range parents {
		next := step.next
		if _, present := current[file]; !present || next == "" {
			continue
		}
		chain := []string{file}
		var packages []PackageImport
		for next != "" {
			from := chain[len(chain)-1]
			if packageImport(graph, from, next) {
				packages = append(packages, PackageImport{From: from, Directory: path.Dir(next)})
			}
			chain = append(chain, next)
			next = parents[next].next
		}
		if old, ok := paths[file]; !ok || len(chain) < len(old.Path) {
			paths[file] = ImpactPath{File: file, Path: chain, Snapshot: snapshot, PackageImports: packages}
		}
	}
}

func (out *Impact) groupPaths(paths map[string]ImpactPath, current map[string]bool) {
	for _, p := range paths {
		switch {
		case current[p.File]:
			out.Tests = append(out.Tests, p)
		case len(p.Path) == 2:
			out.Direct = append(out.Direct, p)
		default:
			out.Indirect = append(out.Indirect, p)
		}
	}
	for _, group := range [][]ImpactPath{out.Direct, out.Indirect, out.Tests} {
		sort.Slice(group, func(i, j int) bool {
			if len(group[i].Path) != len(group[j].Path) {
				return len(group[i].Path) < len(group[j].Path)
			}
			return group[i].File < group[j].File
		})
	}
}

func reverseImports(graph *codegraph.Graph) map[string][]string {
	users := map[string][]string{}
	for from, imports := range graph.Imports {
		for _, to := range imports {
			users[to] = append(users[to], from)
		}
	}
	return users
}

func packageImport(graph *codegraph.Graph, from, to string) bool {
	dirs := graph.GoPackageImports[from]
	return len(dirs) > 0 && dirs[path.Dir(to)]
}

type impactParent struct {
	next     string
	depth    int
	packages int
}

// A multi-source breadth-first search gives one shortest explanation even
// in cycles. Sort each frontier for a stable tie break in diamonds.
func impactParents(graph *codegraph.Graph, targets []string, depth int) map[string]impactParent {
	users := reverseImports(graph)
	parent := map[string]impactParent{}
	// Among equally short explanations prefer fewer package-wide steps.
	// Parents at the current depth can change until the level is complete.

	for _, target := range targets {
		parent[target] = impactParent{}
	}
	frontier := targets
	for level := 1; len(frontier) > 0 && (depth == 0 || level <= depth); level++ {
		var next []string
		for _, target := range frontier {
			for _, user := range users[target] {
				prior, seen := parent[user]
				if seen && prior.depth != level {
					continue
				}
				count := parent[target].packages
				if packageImport(graph, user, target) {
					count++
				}
				if seen && count >= prior.packages {
					continue
				}
				if !seen {
					next = append(next, user)
				}
				parent[user] = impactParent{next: target, depth: level, packages: count}
			}
		}
		sort.Strings(next)
		frontier = next
	}
	return parent
}
