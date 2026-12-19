package architecture

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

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
	v := m.Map("", budget)
	groups := map[string]int{}
	for i, group := range v.Layers().Tangles {
		for _, node := range group {
			groups[v.Nodes[node].ID] = i + 1
		}
	}
	paths := make([]string, 0, len(m.Files))
	items := map[string]*Intervention{}
	prefix, err := within(r.Root, dir)
	if err != nil {
		return nil, err
	}
	for _, f := range m.Files {
		if (prefix == "." || strings.HasPrefix(f.Path, prefix+"/")) && (skip == nil || !skip(filepath.Join(r.Root, f.Path))) {
			paths = append(paths, f.Path)
		}
		items[f.Path] = &Intervention{File: f.Path}
	}
	for _, f := range g.Files {
		from := items[f.Path]
		test := f.Test || arch.IsTest(f.Path)
		for _, target := range g.Imports[f.Path] {
			to := items[target]
			if to == nil || f.Path == target {
				continue
			}
			if test {
				to.Tests++
				continue
			}
			if from == nil {
				continue
			}
			to.Importers++
			a, b := v.OwnerOf(f.Path), v.OwnerOf(target)
			if a != b && groups[a] != 0 && groups[a] == groups[b] && from.CycleTarget == "" {
				from.CycleTarget = target
			}
		}
	}
	history := changes(r)
	authors := map[string]map[string]int{}
	for _, commit := range history {
		for _, file := range commit.Files {
			if x := items[file]; x != nil {
				x.Commits++
				if authors[file] == nil {
					authors[file] = map[string]int{}
				}
				authors[file][commit.Author]++
			}
		}
	}
	p := &Plan{Root: r.Root, History: len(history) > 0, Items: []Intervention{}}
	// Bound the number of source buffers and syntax trees in memory.
	type job struct {
		file string
		src  []byte
	}
	jobs := make(chan job)
	var wg sync.WaitGroup
	var mu sync.Mutex
	unmeasured := func(file string) {
		mu.Lock()
		p.Unmeasured = append(p.Unmeasured, file)
		mu.Unlock()
	}
	for range min(len(paths), runtime.GOMAXPROCS(0), 4) {
		wg.Go(func() {
			for j := range jobs {
				x := items[j.file]
				for _, n := range authors[j.file] {
					x.TopShare = max(x.TopShare, 100*n/x.Commits)
				}
				name, s, parsed := complexity.Focus(j.file, j.src)
				if !parsed {
					unmeasured(j.file)
				}
				if s != nil {
					x.Function, x.Line, x.Cognitive, x.Cyclomatic = name, s.Line, s.Cognitive, s.Cyclomatic
					for _, step := range s.Steps {
						if int(step.Points) > x.DecisionPoints {
							x.DecisionLine, x.DecisionPoints = step.Line, int(step.Points)
						}
					}
				}
			}
		})
	}
	ours := map[string]bool{}
	err = r.ReadWorkingFiles(paths, func(file string, src []byte, err error) {
		if err != nil {
			unmeasured(file)
			return
		}
		if generated.Match(src[:min(len(src), 1024)]) {
			return
		}
		ours[file] = true
		jobs <- job{file, src}
	})
	close(jobs)
	wg.Wait()
	if err != nil {
		return nil, err
	}
	sort.Strings(p.Unmeasured)
	p.Files = len(ours) + len(p.Unmeasured)
	for file := range ours {
		if x := items[file]; x.rank() {
			p.Items = append(p.Items, *x)
		}
	}
	sort.Slice(p.Items, func(i, j int) bool {
		a, b := p.Items[i], p.Items[j]
		if a.Points == b.Points {
			return a.File < b.File
		}
		return a.Points > b.Points
	})
	// One intervention per connected group of cyclic components.
	seen := map[int]bool{}
	unique := p.Items[:0]
	for _, x := range p.Items {
		if x.CycleTarget != "" {
			group := groups[v.OwnerOf(x.File)]
			if seen[group] {
				continue
			}
			seen[group] = true
		}
		unique = append(unique, x)
	}
	p.Items = unique
	p.Candidates = len(p.Items)
	p.Items = p.Items[:min(len(p.Items), limit)]
	return p, nil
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
