package architecture

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Impact describes potential dependents of source files. Paths follow import
// direction from the dependent back to a target, never across revisions.
type Impact struct {
	MaxDepth int          `json:"maxDepth"`
	Base     string       `json:"base,omitempty"`
	Targets  []string     `json:"targets"`
	Skipped  []string     `json:"skipped"`
	Direct   []ImpactPath `json:"direct"`
	Indirect []ImpactPath `json:"indirect"`
	Tests    []ImpactPath `json:"tests"`
}

type ImpactPath struct {
	File string   `json:"file"`
	Path []string `json:"path"`
	// Snapshot says which graph provides this evidence.
	Snapshot string `json:"snapshot"`
}

// FileImpact accepts explicit files relative to dir. Without files it reads
// the Git diff, including staged, unstaged and untracked source files.
func FileImpact(dir string, names []string, base string, depth int) (*Impact, error) {
	if depth < 0 {
		return nil, fmt.Errorf("max-depth must be non-negative")
	}
	r, err := repo.Open(dir)
	if err != nil {
		return nil, err
	}
	var targets []string
	var sha string
	explicit := len(names) > 0
	if explicit {
		if base != "" {
			return nil, fmt.Errorf("use --base without file arguments to analyze a Git change")
		}
		for _, name := range names {
			if !filepath.IsAbs(name) {
				name = filepath.Join(dir, name)
			}
			abs, err := filepath.Abs(name)
			if err != nil {
				return nil, err
			}
			// Git reports a physical root even when --root uses a symlink.
			if r.Git {
				if parent, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
					abs = filepath.Join(parent, filepath.Base(abs))
				}
			}
			rel, err := filepath.Rel(r.Root, abs)
			if err != nil || !filepath.IsLocal(rel) {
				return nil, fmt.Errorf("file outside project: %s", name)
			}
			targets = append(targets, filepath.ToSlash(rel))
		}
	} else {
		if !r.Git {
			return nil, fmt.Errorf("provide source files or run impact inside a Git repository")
		}
		if base == "" {
			base = "HEAD"
		}
		sha, err = r.Resolve(base)
		if err != nil {
			return nil, err
		}
		sha, err = r.MergeBase(sha, "HEAD")
		if err != nil {
			return nil, err
		}
		changed, err := r.Git_("diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", sha, "--")
		if err != nil {
			return nil, err
		}
		added, err := r.Git_("ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return nil, err
		}
		for _, name := range strings.Split(changed+added, "\x00") {
			if name != "" {
				targets = append(targets, name)
			}
		}
	}
	head := &codegraph.Graph{}
	var previous *codegraph.Graph
	if len(targets) > 0 {
		head, err = r.Tree()
		if err != nil {
			return nil, err
		}
		if sha != "" {
			previous, err = r.At(sha, "impact")
			if err != nil {
				return nil, err
			}
		}
	}
	result := traceImpact(head, previous, targets, depth)
	result.Base = sha
	if explicit && len(result.Skipped) > 0 {
		return nil, fmt.Errorf("file not found in the analyzed source graph: %s", strings.Join(result.Skipped, ", "))
	}
	return result, nil
}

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
	paths := map[string]ImpactPath{}
	for _, snapshot := range []struct {
		name  string
		graph *codegraph.Graph
	}{{"working", head}, {"base", previous}} {
		if snapshot.graph == nil {
			continue
		}
		parents := impactParents(snapshot.graph, out.Targets, depth)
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
				paths[file] = ImpactPath{File: file, Path: chain, Snapshot: snapshot.name}
			}
		}
	}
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
	return out
}

// A multi-source breadth-first search gives one shortest explanation even
// in cycles. Sort each frontier for a stable tie break in diamonds.
func impactParents(graph *codegraph.Graph, targets []string, depth int) map[string]string {
	users := map[string][]string{}
	for from, imports := range graph.Imports {
		for _, to := range imports {
			users[to] = append(users[to], from)
		}
	}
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
