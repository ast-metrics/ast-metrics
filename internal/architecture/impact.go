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
		return nil, fmt.Errorf("use --max-depth 1 for direct dependencies or 0 for all levels")
	}
	r, err := repo.Open(dir)
	if err != nil {
		return nil, err
	}
	targets, sha, err := impactTargets(r, dir, names, base)
	if err != nil {
		return nil, err
	}
	head, previous, err := impactGraphs(r, targets, sha)
	if err != nil {
		return nil, err
	}
	result := traceImpact(head, previous, targets, depth)
	result.Base = sha
	if len(names) > 0 && len(result.Skipped) > 0 {
		return nil, fmt.Errorf("cannot analyze %q. Check the path relative to %q and make sure the file is supported and not ignored by Git", result.Skipped[0], dir)
	}
	return result, nil
}

func impactTargets(r *repo.Repo, dir string, names []string, base string) ([]string, string, error) {
	if len(names) == 0 {
		return changedPaths(r, base)
	}
	if base != "" {
		return nil, "", fmt.Errorf("choose either file paths or --base. Remove the paths to check the whole branch")
	}
	var targets []string
	for _, name := range names {
		path, err := impactPath(r, dir, name)
		if err != nil {
			return nil, "", err
		}
		targets = append(targets, path)
	}
	return targets, "", nil
}

func impactPath(r *repo.Repo, dir, name string) (string, error) {
	if !filepath.IsAbs(name) {
		name = filepath.Join(dir, name)
	}
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	// Git reports a physical root even when --root uses a symlink.
	if r.Git {
		if parent, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
			abs = filepath.Join(parent, filepath.Base(abs))
		}
	}
	rel, err := filepath.Rel(r.Root, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("file outside project: %s", name)
	}
	return filepath.ToSlash(rel), nil
}

func changedPaths(r *repo.Repo, base string) ([]string, string, error) {
	if !r.Git {
		return nil, "", fmt.Errorf("no Git repository here. Pass a source file, for example ast-metrics impact src/store.go")
	}
	if base == "" {
		base = "HEAD"
	}
	sha, err := r.Resolve(base)
	if err != nil {
		return nil, "", err
	}
	sha, err = r.MergeBase(sha, "HEAD")
	if err != nil {
		return nil, "", err
	}
	changed, err := r.Git_("diff", "--name-only", "--no-renames", "--no-ext-diff", "-z", sha, "--")
	if err != nil {
		return nil, "", err
	}
	added, err := r.Git_("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, "", err
	}
	if changed == "" && added == "" {
		return nil, sha, nil
	}
	return strings.Split(strings.TrimSuffix(changed+added, "\x00"), "\x00"), sha, nil
}

func impactGraphs(r *repo.Repo, targets []string, sha string) (*codegraph.Graph, *codegraph.Graph, error) {
	if len(targets) == 0 {
		return &codegraph.Graph{}, nil, nil
	}
	head, err := r.Tree()
	if err != nil || sha == "" {
		return head, nil, err
	}
	previous, err := r.At(sha, "impact")
	return head, previous, err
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
