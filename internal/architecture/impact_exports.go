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

// Export describes a declaration, not a verdict on source compatibility.
// Removed declarations point to the base, all others to the working tree.
type Export struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Change string `json:"change,omitempty"`
}

type declaration struct {
	Export
	signature string
}

type declarations map[string]declaration

// Keep the existing Go result type available to callers.
type GoExport = Export

type exportLanguage struct {
	matches func(codegraph.File) bool
	scope   func(string) string
	read    func(declarations, string, []byte) bool
}

var goAPI = exportLanguage{
	matches: func(f codegraph.File) bool {
		return strings.HasSuffix(f.Path, ".go") && !strings.HasSuffix(f.Path, "_test.go")
	},
	scope: path.Dir,
	read:  declarations.read,
}

var typeScriptAPI = exportLanguage{
	matches: func(f codegraph.File) bool {
		return !f.Test && (strings.HasSuffix(f.Path, ".ts") || strings.HasSuffix(f.Path, ".tsx"))
	},
	scope: func(file string) string { return file },
	read:  declarations.readTypeScript,
}

func (lang exportLanguage) sources(graph *codegraph.Graph, targets []string) []string {
	if graph == nil {
		return nil
	}
	wanted := map[string]bool{}
	for _, name := range targets {
		wanted[name] = true
	}
	var files []string
	for _, f := range graph.Files {
		if wanted[f.Path] && lang.matches(f) {
			files = append(files, f.Path)
		}
	}
	return files
}

func (lang exportLanguage) scan(r *Impact, repository *repo.Repo, head, previous *codegraph.Graph) ([]Export, []string) {
	before, after := declarations{}, declarations{}
	skipped := map[string]bool{}
	old := lang.sources(previous, r.Targets)
	err := repository.ReadBlobs(r.Base, old, func(file string, data []byte) {
		if !lang.read(before, file, data) {
			skipped[lang.scope(file)] = true
		}
	})
	if err != nil {
		for _, file := range old {
			skipped[lang.scope(file)] = true
		}
	}
	lang.readCurrent(after, repository.Root, lang.sources(head, r.Targets), skipped)
	var unchecked []string
	for dir := range skipped {
		unchecked = append(unchecked, dir)
	}
	sort.Strings(unchecked)
	return lang.compare(r.Base, before, after, skipped), unchecked
}

func (lang exportLanguage) compare(base string, before, after declarations, skipped map[string]bool) []Export {
	var exports []Export
	for key, d := range after {
		if skipped[lang.scope(d.File)] {
			continue
		}
		if base != "" {
			d.Change = "added"
			if old, ok := before[key]; ok {
				if old.signature == d.signature {
					continue
				}
				d.Change = "changed"
			}
		}
		exports = append(exports, d.Export)
	}
	for key, d := range before {
		if _, ok := after[key]; !ok && !skipped[lang.scope(d.File)] {
			d.Change = "removed"
			exports = append(exports, d.Export)
		}
	}
	slices.SortFunc(exports, func(a, b Export) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
	})
	return exports
}

func (lang exportLanguage) readCurrent(after declarations, dir string, current []string, skipped map[string]bool) {
	if len(current) == 0 {
		return
	}
	root, err := os.OpenRoot(dir)
	if err == nil {
		defer root.Close()
	}
	for _, file := range current {
		if err != nil {
			skipped[lang.scope(file)] = true
			continue
		}
		src, readErr := root.ReadFile(file)
		if readErr != nil || !lang.read(after, file, src) {
			skipped[lang.scope(file)] = true
		}
	}
}
