package architecture

import (
	"path/filepath"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// scopeOf names the directory of the repository a path points to, relative
// to its root: empty for the root itself. In a monorepo, the reader asked
// about one project and reads its names the way that project spells them.
func scopeOf(r *repo.Repo, path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	root := r.Root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return ""
	}
	return filepath.ToSlash(rel)
}

// inside tells whether a repository path lies in the scope.
func (c *Change) inside(name string) bool {
	return c.Scope == "" || name == c.Scope || strings.HasPrefix(name, c.Scope+"/")
}

// local spells a repository path from the scope. A path outside keeps its
// full name, so that it cannot be taken for one of the project.
func (c *Change) local(name string) string {
	if c.Scope == "" || !c.inside(name) {
		return name
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(name, c.Scope), "/")
	if rest == "*" {
		return arch.Root + "*"
	}
	return rest
}

func (c *Change) localAll(names []string) []string {
	for i, name := range names {
		names[i] = c.local(name)
	}
	return names
}

// concerns tells whether a fact touches the scope.
func (c *Change) concerns(f arch.Fact) bool {
	return c.Scope == "" || c.inside(f.From) || f.To != "" && c.inside(f.To)
}

// localFact spells a fact from the scope.
func (c *Change) localFact(f arch.Fact) arch.Fact {
	if c.Scope == "" {
		return f
	}
	f.Dir, f.From, f.To = c.local(f.Dir), c.local(f.From), c.local(f.To)
	for i := range f.ReturnSteps {
		f.ReturnSteps[i].From, f.ReturnSteps[i].To = c.local(f.ReturnSteps[i].From), c.local(f.ReturnSteps[i].To)
	}
	for i := range f.Samples {
		f.Samples[i] = [2]string{c.local(f.Samples[i][0]), c.local(f.Samples[i][1])}
	}
	f.Path, f.Spread, f.Uses, f.UsedBy = c.localAll(f.Path), c.localAll(f.Spread), c.localAll(f.Uses), c.localAll(f.UsedBy)
	f.FileExamples = c.localAll(f.FileExamples)
	return f
}

// localDetails spells the rest of the page from the scope, and leaves out
// the files of other projects that the same commits touched.
func (c *Change) localDetails() {
	if c.Scope == "" {
		return
	}
	for i := range c.Copies {
		c.Copies[i].File, c.Copies[i].In = c.local(c.Copies[i].File), c.local(c.Copies[i].In)
	}
	if c.Scores != nil {
		rows := c.Scores.Rows[:0]
		for _, row := range c.Scores.Rows {
			if c.inside(row.File) {
				row.File = c.local(row.File)
				rows = append(rows, row)
			}
		}
		c.Scores.Rows = rows
		c.Scores.Skipped = c.localAll(c.Scores.Skipped)
	}
	if c.Watch != nil {
		groups := c.Watch.Groups[:0]
		for _, g := range c.Watch.Groups {
			if !c.inside(g.Source) {
				continue
			}
			g.Source = c.local(g.Source)
			for i := range g.Candidates {
				g.Candidates[i].File = c.local(g.Candidates[i].File)
			}
			groups = append(groups, g)
		}
		c.Watch.Groups = groups
		c.Watch.Matches = 0
		for _, g := range groups {
			c.Watch.Matches += len(g.Candidates)
		}
	}
}

// wiring tells a dependency of the files at the top of a directory on one of
// its own subdirectories: a module that assembles its parts, which says
// nothing about the shape of the project.
func wiring(f arch.Fact) bool {
	if f.Kind != arch.Dependency && f.Kind != arch.Dropped {
		return false
	}
	if f.From != arch.Own && !strings.HasSuffix(f.From, "/"+arch.Own) {
		return false
	}
	dir := strings.TrimSuffix(strings.TrimSuffix(f.From, arch.Own), "/")
	return dir != "" && strings.HasPrefix(f.To, dir+"/")
}
