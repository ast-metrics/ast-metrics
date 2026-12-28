package command

import (
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/architecture/complexity"
	"github.com/ast-metrics/ast-metrics/internal/report"
	"github.com/ast-metrics/ast-metrics/internal/review"
)

// Write the reports even when the CI policy requires a nonzero exit.
func (c *ReviewCommand) finish(result *review.Result) error {
	result.Gate = result.EvaluateGate(c.FailOn)

	if err := c.render(result); err != nil {
		return err
	}

	if level := strings.ToLower(strings.TrimSpace(c.FailOn)); result.Gate == "incomplete" && result.Unreadable > 0 && level != "" && level != "never" {
		return fmt.Errorf("review incomplete: %d modified files can no longer be parsed", result.Unreadable)
	}
	if result.Gate == "failed" {
		return fmt.Errorf("quality gate failed with --fail-on %s (%d high, %d medium, %d low)", c.FailOn,
			result.Summary.High, result.Summary.Medium, result.Summary.Low)
	}
	return nil
}

// A review may be printed and saved in the same format. Render each
// representation at most once and keep JSON free of status messages.
func (c *ReviewCommand) render(result *review.Result) error {
	markdown := sync.OnceValue(func() string { return result.Markdown(c.MaxFindings) })
	json := sync.OnceValues(result.JSON)
	var text string
	switch strings.ToLower(strings.TrimSpace(c.Format)) {
	case "", "text", "terminal":
		text = result.Text(c.MaxFindings)
	case "markdown":
		text = markdown()
	case "json":
		var err error
		text, err = json()
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unknown format %q. Use --format text, markdown or json", c.Format)
	}
	if _, err := io.WriteString(c.out, text); err != nil {
		return fmt.Errorf("cannot write review output: %w", err)
	}
	if c.Output != "" {
		if err := c.save(result); err != nil {
			return err
		}
	}
	if plain := strings.ToLower(strings.TrimSpace(c.Format)); plain == "" || plain == "text" || plain == "terminal" {
		if c.Output != "" {
			fmt.Fprintf(c.out, "\nSaved %s\n", c.Output)
		} else if len(result.Regressions) > 0 {
			fmt.Fprintf(c.out, "\nTo see the change in your browser, run ast-metrics review --base %s -o changes.html\n", result.BaseRef)
		}
	}
	if c.ReportMarkdown != "" {
		if err := report.WriteFile(c.ReportMarkdown, []byte(markdown()), 0644); err != nil {
			return err
		}
	}
	if c.ReportJson != "" {
		data, err := json()
		if err != nil {
			return err
		}
		if err = report.WriteFile(c.ReportJson, []byte(data), 0644); err != nil {
			return err
		}
	}
	if c.ReportSarif != "" {
		_, err := report.GenerateSarifFromOutcomes(c.ReportSarif, result.ToRuleOutcomes(), c.ReportSarifMaxLevel)
		return err
	}
	return nil
}

// reviewOutputs are the extensions --output knows.
var reviewOutputs = map[string]bool{".html": true, ".md": true, ".json": true, ".sarif": true, ".txt": true}

func (c *ReviewCommand) save(result *review.Result) error {
	var data string
	switch strings.ToLower(filepath.Ext(c.Output)) {
	case ".html":
		change, err := architecture.CheckForReport(c.root, result.BaseSha)
		if err != nil {
			return fmt.Errorf("cannot build the change report: %w", err)
		}
		// The comparison point is a commit; the reader knows the branch by its name.
		change.Since = result.BaseRef
		change.Findings = findingsPage(result)
		var page strings.Builder
		if err := change.WriteHTML(&page); err != nil {
			return err
		}
		data = page.String()
	case ".md":
		data = result.Markdown(c.MaxFindings)
	case ".json":
		var err error
		if data, err = result.JSON(); err != nil {
			return err
		}
	case ".sarif":
		_, err := report.GenerateSarifFromOutcomes(c.Output, result.ToRuleOutcomes(), c.ReportSarifMaxLevel)
		return err
	default:
		data = result.Text(c.MaxFindings)
	}
	return report.WriteFile(c.Output, []byte(data), 0644)
}

// decisionsIn reads the branches of the functions of a repository whose
// complexity went up, each file parsed once.
func decisionsIn(root string, regressions []review.Finding) func(file, function string, line int) []review.Decision {
	files := map[string]map[string]*complexity.Score{}
	for _, f := range regressions {
		if f.AboutComplexity() {
			files[f.File] = nil
		}
	}
	names := slices.Collect(maps.Keys(files))
	scores := make([]map[string]*complexity.Score, len(names))
	var next atomic.Int64
	var workers sync.WaitGroup
	for range min(len(names), runtime.GOMAXPROCS(0)) {
		workers.Go(func() {
			for i := next.Add(1) - 1; i < int64(len(names)); i = next.Add(1) - 1 {
				if src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(names[i]))); err == nil {
					scores[i] = complexity.Measure(names[i], src)
				}
			}
		})
	}
	workers.Wait()
	for i, name := range names {
		files[name] = scores[i]
	}
	return func(file, function string, line int) []review.Decision {
		score := files[file][function]
		if score == nil || score.Line != line {
			return nil
		}
		out := make([]review.Decision, len(score.Steps))
		for i, step := range score.Steps {
			out[i] = review.Decision{Line: step.Line, Points: int(step.Points), Kind: strings.ToLower(step.Kind)}
		}
		return out
	}
}
