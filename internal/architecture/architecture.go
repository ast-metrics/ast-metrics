// Package architecture reads the architecture a project already has from
// its imports: the components, the layers they sit on, the dependencies
// that run against them, and how all of that came to be.
package architecture

import (
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/history"
	"github.com/ast-metrics/ast-metrics/internal/architecture/render"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// budget is how many components the map shows before it groups them.
const budget = 20

// Year is how far back the story goes, and points how many moments of it
// are read: one a month.
const (
	Year   = 365 * 24 * time.Hour
	points = 12
)

// Options tell what to read besides the map.
type Options struct {
	// History adds the story of the last year to the page.
	History bool
	// Progress, when set, is told what is being read.
	Progress io.Writer
	// Measure, when set, weighs the code laid out in a directory: every
	// moment of the story is then measured the way the analysis measures
	// today's code. Scope names what it measures, for what is kept of it.
	Measure func(dir string) (Measure, error)
	Scope   string
}

// Report is the architecture of a project, ready to be written.
type Report struct {
	// Lead is the verdict, Insight the one thing worth knowing next, and
	// Size the numbers behind them.
	Lead, Insight, Size string
	// HTML is the page: the map, and the story when it was asked for.
	HTML string
	// Rules are the same as instructions for a team or a coding agent.
	Rules string
	// Note says what could not be read, when something could not.
	Note string
	// Trend holds the moments of the story, the oldest first. The last is
	// today's, whose measure is left to the caller.
	Trend []Moment
}

// Read reads the architecture of the project a path belongs to.
func Read(path string, opts Options) (*Report, error) {
	r, err := repo.Open(path)
	if err != nil {
		return nil, err
	}
	graph, err := r.Tree()
	if err != nil {
		return nil, err
	}
	m := arch.Build(graph, arch.Options{})
	if len(m.Files) == 0 {
		return nil, fmt.Errorf("no source file found in %s", r.Root)
	}
	view := m.Map("", budget)
	layers := view.Layers()
	name := filepath.Base(r.Root)
	report := &Report{Rules: render.Rules(view, layers)}
	report.Lead, report.Insight, report.Size = render.Verdict(view, layers)
	if opts.History {
		switch story, err := history.Run(r, history.Options{Points: points, Since: Year, Budget: budget, Pictures: true, Progress: opts.Progress}); {
		case !r.Git:
			report.Note = "The history was left out: " + r.Root + " is not a git repository."
		case err != nil:
			report.Note = "The history was left out: " + err.Error() + "."
		default:
			report.HTML = history.HTML(name, story)
			report.Trend = trend(r, story, opts)
			return report, nil
		}
	}
	report.HTML = render.NewPage(name, time.Now().Format("2 January 2006"), m, budget).HTML()
	return report, nil
}
