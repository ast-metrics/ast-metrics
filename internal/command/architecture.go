package command

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/report"
)

// ArchitecturePage is the file the architecture is written to.
const ArchitecturePage = "ast-metrics-architecture.html"

// writeArchitecture reads the architecture of the first analyzed path and
// writes what was asked for: the page, in the HTML report when there is one,
// and the rules. It returns the files
// written and the architecture in a sentence.
func (v *AnalyzeCommand) writeArchitecture(reporters []report.Reporter, today analyzer.Aggregated) ([]report.GeneratedReport, string, error) {
	path := "."
	if len(v.Configuration.SourcesToAnalyzePath) > 0 {
		path = v.Configuration.SourcesToAnalyzePath[0]
	}
	options := architecture.Options{History: v.Configuration.History, Language: v.Configuration.Language}
	// A year of history takes seconds the first time: say what is going on
	// to who is watching, and nothing to a log.
	if !v.isInteractive && term.IsTerminal(int(os.Stderr.Fd())) {
		options.Progress = os.Stderr
	}
	// The trends of a report are its own numbers at every moment of the
	// story: they are measured only for a report that shows them.
	if v.Configuration.Reports.Html != "" && options.History {
		options.Measure, options.Scope = v.measure, strings.Join(v.Configuration.SourcesToAnalyzePath, "\x00")
	}
	options.Complexity = complexityOf(path, today)
	read, err := architecture.Read(path, options)
	if err != nil {
		return nil, "", err
	}
	trends := ""
	if n := len(read.Trend); n >= 2 {
		read.Trend[n-1].Measure = measureOf(today)
		if data, err := json.Marshal(read.Trend); err == nil {
			trends = string(data)
		}
	}
	var written []report.GeneratedReport
	// With an HTML report the page belongs to it: one more entry of its
	// navigation, not a file apart.
	inReport := false
	if v.Configuration.Architecture {
		for _, reporter := range reporters {
			if html, ok := reporter.(*report.HtmlReportGenerator); ok {
				html.Architecture, html.Trends, inReport = read.HTML, trends, true
			}
		}
	}
	if v.Configuration.Architecture && v.Configuration.ArchitecturePage && !inReport {
		if err := os.WriteFile(ArchitecturePage, []byte(read.HTML), 0o644); err != nil {
			return nil, "", err
		}
		description := "The architecture read from the imports: components, layers, and the way out of the dependencies that run against them."
		if v.Configuration.History && read.Note == "" {
			description = "The architecture read from the imports, and how it got there over the last year."
		}
		written = append(written, report.GeneratedReport{Path: ArchitecturePage, Type: "file", Description: description, Icon: "🏛️"})
	}
	if target := v.Configuration.ArchitectureRules; target != "" {
		if err := os.WriteFile(target, []byte(read.Rules), 0o644); err != nil {
			return nil, "", err
		}
		written = append(written, report.GeneratedReport{Path: target, Type: "file", Description: "The architecture as instructions for a team or a coding agent. Paste them in CLAUDE.md or AGENTS.md.", Icon: "📄"})
	}
	summary := "Architecture\n  " + read.Lead
	if read.Insight != "" {
		summary += " " + read.Insight
	}
	summary += "\n  " + read.Size
	if read.Note != "" {
		summary += "\n  " + read.Note
	}
	return written, summary, nil
}

// measure weighs the code of a past revision laid out in dir, the way the
// analysis weighs today's: same sources, same configuration, same numbers.
func (v *AnalyzeCommand) measure(dir string) (architecture.Measure, error) {
	config, err := configurationOfRevision(v.Configuration, dir)
	if err != nil || len(config.SourcesToAnalyzePath) == 0 {
		return architecture.Measure{}, err
	}
	parsed, err := engine.ParseFiles(config, v.runners)
	if err != nil {
		return architecture.Measure{}, err
	}
	aggregator := analyzer.NewAggregator(analyzer.AnalyzeFiles(parsed, nil), nil)
	return measureOf(aggregator.Aggregates().Combined), nil
}

// configurationOfRevision turns the configuration of a project into the one
// that analyzes a past revision of it, laid out in dir: every source, and the
// directory its exclude patterns are written against, move from the repository
// to dir. Without the latter the patterns would see where dir itself lies,
// under .git, and "/.git/" would leave every file out.
func configurationOfRevision(today *configuration.Configuration, dir string) (*configuration.Configuration, error) {
	config := *today
	config.FileDiscovery = nil
	config.SourcesToAnalyzePath, config.Scopes = nil, nil
	if len(today.SourcesToAnalyzePath) == 0 {
		return &config, nil
	}
	r, err := repo.Open(today.SourcesToAnalyzePath[0])
	if err != nil {
		return nil, err
	}
	then := func(path string) (string, bool) {
		rel, err := filepath.Rel(r.Root, resolved(path))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", false
		}
		return filepath.Join(dir, rel), true
	}
	root := dir
	if wd, err := os.Getwd(); err == nil {
		if moved, ok := then(wd); ok {
			root = moved
		}
	}
	for _, scope := range today.Scopes {
		path, ok := then(scope.Path)
		// A directory that did not exist yet held no code.
		if !ok || !exists(path) {
			continue
		}
		moved := configuration.Scope{Path: path, Configuration: scope.Configuration, Root: root}
		if scope.Root != "" {
			moved.Root = path
		}
		if scope.Configuration == today {
			moved.Configuration = &config
		}
		config.SourcesToAnalyzePath = append(config.SourcesToAnalyzePath, path)
		config.Scopes = append(config.Scopes, moved)
	}
	return &config, nil
}

// resolved names a path the way git names it, through symbolic links.
func resolved(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if target, err := filepath.EvalSymlinks(absolute); err == nil {
		return target
	}
	return absolute
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// measureOf reads from an analysis the numbers a trend follows.
func measureOf(a analyzer.Aggregated) architecture.Measure {
	m := architecture.Measure{
		Files: a.NbFiles, Lines: int(a.Loc.Sum), Classes: a.NbClasses, Methods: a.NbMethods, Tests: a.NbTestFiles,
		Complexity: a.CyclomaticComplexityPerMethod.Avg, Cognitive: a.CognitiveComplexityPerMethod.Avg, MethodSize: a.LocPerMethod.Avg,
		Cohesion: a.Lcom4PerClass.Avg, Maintainability: a.MaintainabilityIndex.Avg,
		People: a.BusFactor,
	}
	if n := a.CognitiveComplexityPerMethod.Counter; n > 0 {
		m.Hard = 100 * float64(a.MethodsHardToFollow) / float64(n)
	}
	if a.TestQuality != nil {
		m.Isolation = a.TestQuality.GlobalIsolationScore
	}
	if len(a.TopCommitters) > 0 {
		m.TopShare = a.TopCommitters[0].Percentage
	}
	return m
}

// complexityOf adds up, per file, the cognitive complexity of its
// functions, under the path the file has from the root of its repository.
func complexityOf(path string, a analyzer.Aggregated) map[string]int {
	r, err := repo.Open(path)
	if err != nil {
		return nil
	}
	found := map[string]int{}
	for _, file := range a.ConcernedFiles {
		rel, err := filepath.Rel(r.Root, resolved(file.Path))
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		score := 0
		for _, function := range engine.GetFunctionsInFile(file) {
			if s := function.Stmts; s != nil && s.Analyze != nil && s.Analyze.Complexity != nil && s.Analyze.Complexity.Cognitive != nil {
				score += int(*s.Analyze.Complexity.Cognitive)
			}
		}
		if score > 0 {
			found[filepath.ToSlash(rel)] = score
		}
	}
	return found
}
