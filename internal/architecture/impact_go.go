package architecture

import (
	"cmp"
	"os"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// GoExport describes a declaration, not a verdict on source compatibility.
// Removed declarations point to the base, all others to the working tree.
type GoExport struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Change string `json:"change,omitempty"`
}

type declaration struct {
	GoExport
	signature string
}

type declarations map[string]declaration

func goSources(graph *codegraph.Graph, targets []string) []string {
	if graph == nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, name := range targets {
		wanted[name] = true
	}
	var files []string
	for _, f := range graph.Files {
		if wanted[f.Path] && strings.HasSuffix(f.Path, ".go") && !strings.HasSuffix(f.Path, "_test.go") {
			files = append(files, f.Path)
		}
	}
	return files
}

func (r *Impact) goExports(repository *repo.Repo, head, previous *codegraph.Graph) {
	before, after := declarations{}, declarations{}
	skipped := map[string]bool{}
	old := goSources(previous, r.Targets)
	err := repository.ReadBlobs(r.Base, old, func(file string, data []byte) {
		if !before.read(file, data) {
			skipped[path.Dir(file)] = true
		}
	})
	if err != nil {
		for _, file := range old {
			skipped[path.Dir(file)] = true
		}
	}
	after.readCurrent(repository.Root, goSources(head, r.Targets), skipped)
	for dir := range skipped {
		r.GoExportsSkipped = append(r.GoExportsSkipped, dir)
	}
	sort.Strings(r.GoExportsSkipped)
	r.compareExports(before, after, skipped)
}

func (r *Impact) compareExports(before, after declarations, skipped map[string]bool) {
	for key, d := range after {
		if skipped[path.Dir(d.File)] {
			continue
		}
		if r.Base != "" {
			d.Change = "added"
			if old, ok := before[key]; ok {
				if old.signature == d.signature {
					continue
				}
				d.Change = "changed"
			}
		}
		r.GoExports = append(r.GoExports, d.GoExport)
	}
	for key, d := range before {
		if _, ok := after[key]; !ok && !skipped[path.Dir(d.File)] {
			d.Change = "removed"
			r.GoExports = append(r.GoExports, d.GoExport)
		}
	}
	slices.SortFunc(r.GoExports, func(a, b GoExport) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
	})
}

func (after declarations) readCurrent(dir string, current []string, skipped map[string]bool) {
	if len(current) == 0 {
		return
	}
	root, err := os.OpenRoot(dir)
	if err == nil {
		defer root.Close()
	}
	for _, file := range current {
		if err != nil {
			skipped[path.Dir(file)] = true
			continue
		}
		src, readErr := root.ReadFile(file)
		if readErr != nil || !after.read(file, src) {
			skipped[path.Dir(file)] = true
		}
	}
}
