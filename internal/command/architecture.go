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
	options := architecture.Options{History: v.Configuration.History}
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
	root := ""
	if len(v.Configuration.SourcesToAnalyzePath) > 0 {
		if r, err := repo.Open(v.Configuration.SourcesToAnalyzePath[0]); err == nil {
			root = r.Root
		}
	}
	var sources []string
	for _, source := range v.Configuration.SourcesToAnalyzePath {
		rel, err := filepath.Rel(root, source)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		// A directory that did not exist yet held no code.
		if then := filepath.Join(dir, rel); exists(then) {
			sources = append(sources, then)
		}
	}
	if len(sources) == 0 {
		return architecture.Measure{}, nil
	}
	config := *v.Configuration
	config.FileDiscovery = nil
	if err := config.SetSourcesToAnalyzePath(sources); err != nil {
		return architecture.Measure{}, err
	}
	parsed, err := engine.ParseFiles(&config, v.runners)
	if err != nil {
		return architecture.Measure{}, err
	}
	aggregator := analyzer.NewAggregator(analyzer.AnalyzeFiles(parsed, nil), nil)
	return measureOf(aggregator.Aggregates().Combined), nil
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
		absolute, err := filepath.Abs(file.Path)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(r.Root, absolute)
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
