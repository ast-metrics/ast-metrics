package architecture

import (
	"maps"
	"slices"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Each revision has its own declarations but shares the rejected scopes.
// Sort the diagnostics so CLI output and JSON stay reproducible.
func (lang exportLanguage) scan(r *Impact, repository *repo.Repo, head, previous *codegraph.Graph) ([]Export, []string) {
	scan := exportScan{lang, make(map[string]bool)}
	before := scan.base(repository, r.Base, lang.sources(previous, r.Targets))
	after := scan.current(repository, lang.sources(head, r.Targets))
	return lang.compare(r.Base, before, after, scan.skipped), slices.Sorted(maps.Keys(scan.skipped))
}

// Targets are unique and sorted by selectTargets. Graph.Files is sorted
// by path, so a small diff needs no full graph scan or temporary index.
// A deleted file is expected to appear only on the base side.
func (lang exportLanguage) sources(graph *codegraph.Graph, targets []string) []string {
	if graph == nil {
		return nil
	}
	var files []string
	for _, name := range targets {
		i, found := slices.BinarySearchFunc(graph.Files, name, func(f codegraph.File, name string) int {
			return strings.Compare(f.Path, name)
		})
		if found && lang.matches(graph.Files[i]) {
			files = append(files, name)
		}
	}
	return files
}
