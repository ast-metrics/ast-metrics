package architecture

import (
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
	collectPaths(paths, current, impactParents(head, out.Targets, depth), "working")
	if previous != nil {
		collectPaths(paths, current, impactParents(previous, out.Targets, depth), "base")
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

func collectPaths(paths map[string]ImpactPath, current map[string]bool, parents map[string]string, snapshot string) {
	for file, next := range parents {
		if _, present := current[file]; !present || next == "" {
			continue
		}
		chain := []string{file}
		for next != "" {
			chain = append(chain, next)
			next = parents[next]
		}
		if old, ok := paths[file]; !ok || len(chain) < len(old.Path) {
			paths[file] = ImpactPath{File: file, Path: chain, Snapshot: snapshot}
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

// A multi-source breadth-first search gives one shortest explanation even
// in cycles. Sort each frontier for a stable tie break in diamonds.
func impactParents(graph *codegraph.Graph, targets []string, depth int) map[string]string {
	users := reverseImports(graph)
	parent := map[string]string{}
	for _, target := range targets {
		parent[target] = ""
	}
	frontier := targets
	for level := 1; len(frontier) > 0 && (depth == 0 || level <= depth); level++ {
		var next []string
		for _, target := range frontier {
			for _, user := range users[target] {
				if _, ok := parent[user]; ok {
					continue
				}
				parent[user] = target
				next = append(next, user)
			}
		}
		sort.Strings(next)
		frontier = next
	}
	return parent
}
