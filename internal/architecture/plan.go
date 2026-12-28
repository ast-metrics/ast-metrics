package architecture

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/complexity"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

type Plan struct {
	Root       string `json:"-"`
	Files      int    `json:"files"`
	Candidates int    `json:"candidates"`
	// Unmeasured are the files whose functions could not be read.
	Unmeasured []string       `json:"unmeasured,omitempty"`
	History    bool           `json:"hasRecentHistory"`
	Items      []Intervention `json:"items"`
}

type Intervention struct {
	DecisionLine   int    `json:"decisionLine,omitempty"`
	DecisionPoints int    `json:"decisionPoints,omitempty"`
	File           string `json:"file"`
	Function       string `json:"function,omitempty"`
	Line           int    `json:"line,omitempty"`
	Cognitive      int    `json:"cognitive"`
	Cyclomatic     int    `json:"cyclomatic"`
	Importers      int    `json:"importers"`
	Tests          int    `json:"directTestFiles"`
	CycleTarget    string `json:"cycleTarget,omitempty"`
	Commits        int    `json:"commits"`
	TopShare       int    `json:"topAuthorPercent"`
	Points         int    `json:"points"`
	Effort         string `json:"estimatedEffort"`
	Action         string `json:"action"`
}

func (x *Intervention) rank() bool {
	// Avoid recommending work on a simple file just because it changes often.
	if x.CycleTarget == "" && x.Cognitive < 5 && x.Cyclomatic < 6 {
		return false
	}
	x.Points = min(x.Cognitive, 25) + min(max(x.Cyclomatic-1, 0), 10) + min(x.Commits, 20) + min(x.Importers, 15)
	if x.Tests == 0 {
		x.Points += 6
	}
	if x.Commits >= 5 && x.TopShare >= 80 {
		x.Points += 5
	}
	x.Action = "Split one decision out of the function and rerun its tests."
	if x.DecisionLine > 0 && x.DecisionPoints*4 < x.Cognitive {
		// No single branch carries the score: flattening one would not show.
		x.Action = fmt.Sprintf("No single branch explains this score. Extract a block into its own function, starting near line %d, the costliest branch (%d of %d points).", x.DecisionLine, x.DecisionPoints, x.Cognitive)
	} else if x.DecisionLine > 0 {
		x.Action = fmt.Sprintf("Review the branch at line %d. It adds %d cognitive points. Can a guard clause simplify it?", x.DecisionLine, x.DecisionPoints)
	}
	if x.CycleTarget != "" {
		x.Points += 10
		x.Action = "Check whether moving the shared contract can break this cycle."
	}
	if x.Tests == 0 {
		x.Action = "First verify the current behavior with a test. " + x.Action
	}
	x.Effort = "small"
	if x.CycleTarget != "" || x.Importers >= 10 || x.Cyclomatic >= 20 {
		x.Effort = "large"
	} else if x.Cyclomatic >= 10 || x.Importers >= 3 {
		x.Effort = "medium"
	}
	return true
}

// generated is the mark code generators sign their output with.
var generated = regexp.MustCompile(`(?m)^\s*(//|#|/?\*|--).*(Code generated .*DO NOT EDIT|@generated)`)

// RefactoringPlan ranks the files under dir. The rest of the repository still
// counts as importers and tests. skip, given
// an absolute path, leaves out files the project excludes.
func RefactoringPlan(dir string, limit int, skip func(string) bool) (*Plan, error) {
	if limit < 1 {
		return nil, fmt.Errorf("choose a positive number of suggestions with --limit")
	}
	r, err := repo.Open(dir)
	if err != nil {
		return nil, err
	}
	r.TestHelpers = true
	g, err := r.Tree()
	if err != nil {
		return nil, err
	}
	m := arch.Build(g, arch.Options{})
	if len(m.Files) == 0 {
		return nil, fmt.Errorf("no source file found in %s", r.Root)
	}
	prefix, err := within(r.Root, dir)
	if err != nil {
		return nil, err
	}
	// skip sees real paths, like the directory a caller resolves its
	// patterns from.
	real, err := filepath.EvalSymlinks(r.Root)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(m.Files))
	s := survey{items: map[string]*Intervention{}, authors: map[string]map[string]int{}}
	for _, f := range m.Files {
		if (prefix == "." || strings.HasPrefix(f.Path, prefix+"/")) && (skip == nil || !skip(filepath.Join(real, f.Path))) {
			paths = append(paths, f.Path)
		}
		s.items[f.Path] = &Intervention{File: f.Path}
	}
	cycles := cyclesOf(m.Map("", budget))
	s.countImporters(g, cycles)
	history := changes(r)
	s.countCommits(history)
	measured, unmeasured, err := s.measure(r, paths)
	if err != nil {
		return nil, err
	}
	items := s.ranked(measured, cycles)
	// A file that was read and could not be parsed is in both lists.
	all := slices.Concat(measured, unmeasured)
	slices.Sort(all)
	return &Plan{
		Root: r.Root, History: len(history) > 0, Unmeasured: unmeasured,
		Files: len(slices.Compact(all)), Candidates: len(items), Items: items[:min(len(items), limit)],
	}, nil
}

// cycles tells which group of components that import each other a file is in.
type cycles struct {
	view   *arch.View
	groups map[string]int
}

func cyclesOf(v *arch.View) cycles {
	groups := map[string]int{}
	for i, group := range v.Layers().Tangles {
		for _, node := range group {
			groups[v.Nodes[node].ID] = i + 1
		}
	}
	return cycles{v, groups}
}

// group is 0 for a file outside any cycle.
func (c cycles) group(file string) int { return c.groups[c.view.OwnerOf(file)] }

// joined tells that an import goes from a component to another of its cycle.
func (c cycles) joined(from, to string) bool {
	a, b := c.view.OwnerOf(from), c.view.OwnerOf(to)
	return a != b && c.groups[a] != 0 && c.groups[a] == c.groups[b]
}

// survey gathers what is known of each file before ranking them.
type survey struct {
	items map[string]*Intervention
	// authors counts the commits of each author, per file.
	authors map[string]map[string]int
}

func (s survey) countImporters(g *codegraph.Graph, in cycles) {
	for _, f := range g.Files {
		from := s.items[f.Path]
		test := f.Test || arch.IsTest(f.Path)
		for _, target := range g.Imports[f.Path] {
			to := s.items[target]
			switch {
			case to == nil || f.Path == target:
			case test:
				to.Tests++
			case from != nil:
				to.Importers++
				if from.CycleTarget == "" && in.joined(f.Path, target) {
					from.CycleTarget = target
				}
			}
		}
	}
}

func (s survey) countCommits(history []arch.Change) {
	for _, commit := range history {
		for _, file := range commit.Files {
			x := s.items[file]
			if x == nil {
				continue
			}
			x.Commits++
			if s.authors[file] == nil {
				s.authors[file] = map[string]int{}
			}
			s.authors[file][commit.Author]++
		}
	}
}

// measure reads the functions of the files. It returns the files it read, and
// those whose functions could not be, both sorted.
func (s survey) measure(r *repo.Repo, paths []string) (measured, unmeasured []string, err error) {
	// Bound the number of source buffers and syntax trees in memory.
	type job struct {
		file string
		src  []byte
	}
	jobs := make(chan job)
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := func(file string) {
		mu.Lock()
		unmeasured = append(unmeasured, file)
		mu.Unlock()
	}
	for range min(len(paths), runtime.GOMAXPROCS(0), 4) {
		wg.Go(func() {
			for j := range jobs {
				if !s.items[j.file].measure(j.src, s.authors[j.file]) {
					failed(j.file)
				}
			}
		})
	}
	err = r.ReadWorkingFiles(paths, func(file string, src []byte, err error) {
		if err != nil {
			failed(file)
			return
		}
		if generated.Match(src[:min(len(src), 1024)]) {
			return
		}
		measured = append(measured, file)
		jobs <- job{file, src}
	})
	close(jobs)
	wg.Wait()
	sort.Strings(measured)
	sort.Strings(unmeasured)
	return measured, unmeasured, err
}

// measure keeps the hardest function of the file. It is false when the file
// could not be parsed.
func (x *Intervention) measure(src []byte, authors map[string]int) bool {
	for _, n := range authors {
		x.TopShare = max(x.TopShare, 100*n/x.Commits)
	}
	name, s, parsed := complexity.Focus(x.File, src)
	if s == nil {
		return parsed
	}
	x.Function, x.Line, x.Cognitive, x.Cyclomatic = name, s.Line, s.Cognitive, s.Cyclomatic
	for _, step := range s.Steps {
		if int(step.Points) > x.DecisionPoints {
			x.DecisionLine, x.DecisionPoints = step.Line, int(step.Points)
		}
	}
	return parsed
}

// ranked lists what is worth doing, first things first, with one intervention
// per connected group of cyclic components.
func (s survey) ranked(files []string, in cycles) []Intervention {
	all := []Intervention{}
	for _, file := range files {
		if x := s.items[file]; x.rank() {
			all = append(all, *x)
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Points == all[j].Points {
			return all[i].File < all[j].File
		}
		return all[i].Points > all[j].Points
	})
	seen := map[int]bool{}
	return slices.DeleteFunc(all, func(x Intervention) bool {
		if x.CycleTarget == "" {
			return false
		}
		group := in.group(x.File)
		again := seen[group]
		seen[group] = true
		return again
	})
}

// within is the path of dir from root, both freed of symbolic links.
func within(root, dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", err
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	return filepath.ToSlash(rel), err
}
