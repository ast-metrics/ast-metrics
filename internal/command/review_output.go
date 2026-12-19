package command

import (
	"fmt"
	"io"
	"strings"
	"sync"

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
