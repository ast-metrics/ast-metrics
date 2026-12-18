package review

import (
	"encoding/json"
	"fmt"
	"strings"

	requirement "github.com/ast-metrics/ast-metrics/internal/analyzer/requirement"
)

// ValidateGate refuses a fail-on level that is not one. A misspelled level
// would otherwise let every regression through.
func ValidateGate(level string) error {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "", "never", "any", "low", "medium", "high":
		return nil
	}
	return fmt.Errorf("unknown fail-on level %q: expected high, medium, any or never", level)
}

// EvaluateGate gives blocking regressions precedence over incomplete analysis.
// level is one of "high", "medium", "any" (alias of "low"), "never".
func (r *Result) EvaluateGate(level string) string {
	failed := false
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "high":
		failed = r.HasRegressionAtLeast(SeverityHigh)
	case "medium":
		failed = r.HasRegressionAtLeast(SeverityMedium)
	case "any", "low":
		failed = r.HasRegressionAtLeast(SeverityLow)
	case "", "never":
		failed = false
	}
	if failed {
		return "failed"
	}
	if len(r.ParseErrors) > 0 {
		return "incomplete"
	}
	return "passed"
}

func (r *Result) writeParseErrors(b *strings.Builder, limit int, markdown bool) {
	if len(r.ParseErrors) == 0 {
		return
	}
	b.WriteString("\nCheck the syntax in these files, then run review again. Their metrics were skipped.\n\n")
	for i, path := range r.ParseErrors {
		if limit > 0 && i >= limit {
			fmt.Fprintf(b, "- ... and %d more (use --max-findings 0 to see all)\n", len(r.ParseErrors)-limit)
			break
		}
		if markdown {
			path = escapeMarkdown(path)
		}
		fmt.Fprintf(b, "- %q\n", path)
	}
}

func counted(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

func (r *Result) headline() string {
	switch {
	case r.Gate == "failed":
		return "Review failed · " + counted(len(r.Regressions), "regression")
	case len(r.ParseErrors) > 0:
		return "Review incomplete · " + counted(len(r.ParseErrors), "file") + " could not be parsed"
	case len(r.Regressions) > 0:
		return counted(len(r.Regressions), "regression") + " to review"
	case r.Summary.FilesChanged+r.Summary.FilesAdded+r.Summary.FilesDeleted == 0 && len(r.Improvements) == 0:
		return "No changes found in the files reviewed"
	default:
		return "No new or worsened issues found"
	}
}

func (r *Result) statsLine() string {
	s := r.Summary
	var parts []string
	if r.BaseRef != "" {
		parts = append(parts, "Compared with "+r.BaseRef)
	}
	if s.FilesChanged > 0 {
		parts = append(parts, fmt.Sprintf("%d modified", s.FilesChanged))
	}
	if s.FilesAdded > 0 {
		parts = append(parts, fmt.Sprintf("%d added", s.FilesAdded))
	}
	if s.FilesDeleted > 0 {
		parts = append(parts, fmt.Sprintf("%d deleted", s.FilesDeleted))
	}
	return strings.Join(parts, " · ")
}

func (r *Result) breakdown() string {
	var parts []string
	for _, entry := range []struct {
		count int
		label string
	}{{r.Summary.High, "high"}, {r.Summary.Medium, "medium"}, {r.Summary.Low, "low"}} {
		if entry.count > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", entry.count, entry.label))
		}
	}
	if len(r.Improvements) > 0 {
		parts = append(parts, counted(len(r.Improvements), "improvement"))
	}
	return strings.Join(parts, " · ")
}

// metricDelta is the net change of a metric family across every finding,
// e.g. every complexity regression and improvement summed together.
type metricDelta struct {
	label          string
	delta          float64
	decimals       int
	higherIsBetter bool
}

// metricFamilies lists every checklist line, in display order: the internal
// key used to sum matching findings, the label shown to the reader, how many
// decimals its delta needs (Bugs is a small fractional estimate, everything
// else is effectively an integer count), and whether a rising value is good
// news (Maintainability) or bad news (everything else).
//
// The delta itself is always the natural After - Before change, so the
// number reads the same way an English sentence would ("Complexity: +7"
// means complexity went up by 7); the icon alone judges whether that
// direction is good or bad, so numbers never have to lie about their sign
// to fit a single "positive is always better" convention.
var metricFamilies = []struct {
	key            string
	label          string
	decimals       int
	higherIsBetter bool
}{
	{"Complexity", "Complexity", 0, false},
	{"Maintainability", "Ease of maintenance", 0, true},
	{"Coupling", "Outgoing dependencies", 0, false},
	{"Bugs", "Halstead defect estimate", 2, false},
}

// metricDeltas lists only families with findings, in a stable order.
func (r *Result) metricDeltas() []metricDelta {
	sums := map[string]float64{}
	add := func(f Finding) {
		switch {
		case f.Rule == "new-complex-function" || strings.HasPrefix(f.Rule, "complexity-"):
			sums["Complexity"] += f.After - f.Before
		case strings.HasPrefix(f.Rule, "maintainability-"):
			sums["Maintainability"] += f.After - f.Before
		case f.Rule == "coupling-regression":
			sums["Coupling"] += f.After - f.Before
		case strings.HasPrefix(f.Rule, "bugs-"):
			sums["Bugs"] += f.After - f.Before
		}
	}
	for _, f := range r.Regressions {
		add(f)
	}
	for _, f := range r.Improvements {
		add(f)
	}

	deltas := make([]metricDelta, 0, len(metricFamilies))
	for _, family := range metricFamilies {
		if _, found := sums[family.key]; !found {
			continue
		}
		deltas = append(deltas, metricDelta{
			label:          family.label,
			delta:          sums[family.key],
			decimals:       family.decimals,
			higherIsBetter: family.higherIsBetter,
		})
	}
	return deltas
}

// icon is a per-line status marker, so the good/bad signal sits next to each
// metric instead of being collapsed into a single icon on the headline. The
// trailing space is part of the icon itself: "⚠️" renders narrower than "✅"
// and "➖" in most fonts, so it needs an extra space to stay aligned with
// the others.
func (d metricDelta) icon() string {
	if d.delta == 0 {
		return "➖ "
	}
	improved := d.delta < 0
	if d.higherIsBetter {
		improved = d.delta > 0
	}
	if improved {
		return "✅ "
	}
	return "⚠️  "
}

// describe renders the signed, natural delta. The icon already carries the
// good/bad signal, so the number can stay compact and honest about what
// actually changed.
func (d metricDelta) describe() string {
	if d.delta == 0 {
		return fmt.Sprintf("%s: -", d.label)
	}
	return fmt.Sprintf("%s: %+.*f", d.label, d.decimals, d.delta)
}

func (f *Finding) location() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.File
}

func (r *Result) writeCycles(b *strings.Builder, limit int, markdown bool) {
	for i, f := range r.Regressions {
		if limit > 0 && i >= limit {
			break
		}
		if len(f.CyclePath) == 0 {
			continue
		}
		line := "New dependency cycle: " + strings.Join(f.CyclePath, " → ")
		if markdown {
			line = "**" + escapeMarkdown(line) + "**"
		}
		b.WriteString("\n" + line + "\n")
	}
}

func (r *Result) writeContext(b *strings.Builder, markdown bool) {
	deltas := r.metricDeltas()
	if len(deltas) > 0 {
		section(b, "Metric changes across all findings", markdown)
		for _, d := range deltas {
			fmt.Fprintf(b, "- %s%s\n", d.icon(), d.describe())
		}
	}
	if footprint := r.footprintLines(); len(footprint) > 0 {
		if markdown {
			b.WriteString("\n" + escapeMarkdown(strings.Join(footprint, "\n\n")) + "\n")
		} else {
			b.WriteString("\n" + strings.Join(footprint, "\n") + "\n")
		}
	}
}

// Text and Markdown show the same findings, in the same order.
func (r *Result) Text(limit int) string     { return r.report(limit, false) }
func (r *Result) Markdown(limit int) string { return r.report(limit, true) }

func (r *Result) report(limit int, markdown bool) string {
	var b strings.Builder
	if markdown {
		b.WriteString("## AST Metrics · ")
	}
	b.WriteString(r.headline() + "\n")
	for _, line := range []string{r.statsLine(), r.breakdown()} {
		if line == "" {
			continue
		}
		if markdown {
			line = "\n" + escapeMarkdown(line)
		}
		b.WriteString(line + "\n")
	}
	r.writeParseErrors(&b, limit, markdown)
	r.writeCycles(&b, limit, markdown)
	writeFindings(&b, "Regressions", r.Regressions, limit, markdown)
	writeFindings(&b, "Improvements", r.Improvements, 3, markdown)
	r.writeContext(&b, markdown)
	return b.String()
}

func section(b *strings.Builder, title string, markdown bool) {
	if markdown {
		fmt.Fprintf(b, "\n### %s\n\n", title)
	} else {
		fmt.Fprintf(b, "\n%s\n", title)
	}
}

func writeFindings(b *strings.Builder, title string, items []Finding, limit int, markdown bool) {
	if len(items) == 0 {
		return
	}
	section(b, title, markdown)
	for i, f := range items {
		if limit > 0 && i >= limit {
			hint := "Use --max-findings 0 to see all."
			if title == "Improvements" {
				hint = "Use --format json to see all improvements."
			}

			fmt.Fprintf(b, "\n… and %d more. %s\n", len(items)-i, hint)
			break
		}
		writeFinding(b, f, title == "Regressions", markdown)
	}
}

func writeFinding(b *strings.Builder, f Finding, regression, markdown bool) {
	label := f.location()
	if markdown {
		label = "`" + strings.ReplaceAll(label, "`", "&#96;") + "`"
	}
	if f.Subject != "" && f.Subject != f.File {
		label += " · " + display(f.Subject, markdown)
	}
	if regression {
		severity := strings.ToUpper(string(f.Severity))
		if markdown {
			severity = "**" + severity + "**"
		} else {
			severity = "[" + severity + "]"
		}
		label = severity + " " + label
	}
	br := "\n  "
	if markdown {
		br = "  \n  "
	}
	fmt.Fprintf(b, "- %s%s%s", label, br, display(f.readableMessage(), markdown))
	if suggestion := f.nextStep(); regression && suggestion != "" {
		b.WriteString(br + "→ " + display(suggestion, markdown))
	}
	b.WriteByte('\n')
}

// Keep the original rule wording in machine-readable reports.
func (f Finding) readableMessage() string {
	switch f.Rule {
	case "coupling-regression":
		return fmt.Sprintf("Outgoing dependencies increased from %.0f to %.0f.", f.Before, f.After)
	case "complexity-improvement":
		return fmt.Sprintf("Cyclomatic complexity fell from %.0f to %.0f.", f.Before, f.After)
	case "maintainability-improvement":
		return fmt.Sprintf("Maintainability rose from %.0f to %.0f.", f.Before, f.After)
	}
	return strings.ReplaceAll(f.Message, " -> ", " → ")
}

func (f Finding) nextStep() string {
	switch f.Rule {
	case "new-complex-function", "complexity-regression":
		return "Move one branch of this function into a named helper."
	case "maintainability-regression", "new-violation:maintainability":
		return "Start with the longest function in this file. Split out one task."
	case "coupling-regression":
		return "Check whether you can remove one of the new dependencies."
	case "architecture.cycle":
		return "Move shared code into a module both sides can import."
	default:
		return f.Suggestion
	}
}

func display(s string, markdown bool) string {
	if markdown {
		return escapeMarkdown(s)
	}
	return s
}

// JSON renders the full, uncapped machine-readable report.
func (r *Result) JSON() (string, error) {
	out, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	return string(out) + "\n", nil
}

// ToRuleOutcomes converts regressions so they can feed the existing SARIF
// generator. Improvements are not exported to SARIF.
func (r *Result) ToRuleOutcomes() []requirement.RuleOutcome {
	outcomes := make([]requirement.RuleOutcome, 0, len(r.Regressions))
	for _, f := range r.Regressions {
		message := f.Message
		if f.Subject != "" {
			message = f.Subject + ": " + message
		}
		outcomes = append(outcomes, requirement.RuleOutcome{
			Severity: sarifSeverity(f.Severity),
			Rule:     f.Rule,
			Message:  message,
			File:     f.File,
			Line:     f.Line,
		})
	}
	for _, path := range r.ParseErrors {
		outcomes = append(outcomes, requirement.RuleOutcome{
			Severity: requirement.SeverityLow, Rule: "review.parse-error", File: path,
			Message: "Incomplete analysis. Check the file syntax and rerun the review.",
		})
	}
	return outcomes
}

func sarifSeverity(s Severity) requirement.Severity {
	switch s {
	case SeverityHigh:
		return requirement.SeverityHigh
	case SeverityMedium:
		return requirement.SeverityMedium
	default:
		return requirement.SeverityLow
	}
}

// escapeMarkdown neutralizes characters that could open an HTML tag or break
// a table cell. A lone ">" (e.g. in "8 -> 15") is harmless and kept as-is.
func escapeMarkdown(s string) string {
	replacer := strings.NewReplacer("<", "\\<", "|", "\\|")
	return replacer.Replace(s)
}
