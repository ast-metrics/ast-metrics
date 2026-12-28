package review

import (
	"fmt"
	"strings"
)

func (f *Finding) location() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	}
	return f.File
}

// shortlist keeps limit findings, in their order: the worst of each file first,
// so that one large file does not hide the others.
func shortlist(items []Finding, limit int) []Finding {
	if limit <= 0 || len(items) <= limit {
		return items
	}
	keep := make([]bool, len(items))
	seen := map[string]bool{}
	for _, again := range []bool{false, true} {
		for i, f := range items {
			if limit == 0 {
				break
			}
			if keep[i] || (!again && seen[f.File]) {
				continue
			}
			keep[i], seen[f.File] = true, true
			limit--
		}
	}
	var out []Finding
	for i, f := range items {
		if keep[i] {
			out = append(out, f)
		}
	}
	return out
}

// writeFindings writes one entry per file: its worst finding in full, then the
// others on a line each.
func writeFindings(b *strings.Builder, title string, items []Finding, limit int, markdown bool) {
	if len(items) == 0 {
		return
	}
	section(b, title, markdown)
	shown := shortlist(items, limit)
	total := map[string]int{}
	for _, f := range items {
		total[f.File]++
	}
	var files []string
	byFile := map[string][]Finding{}
	for _, f := range shown {
		if byFile[f.File] == nil {
			files = append(files, f.File)
		}
		byFile[f.File] = append(byFile[f.File], f)
	}
	for _, file := range files {
		group := byFile[file]
		// Among the worst, lead with the one that says which line to look at.
		for i, f := range group {
			if f.Severity == group[0].Severity && f.DecisionLine > 0 {
				copy(group[1:i+1], group[:i])
				group[0] = f
				break
			}
		}
		writeFinding(b, group[0], title == "Regressions", markdown)
		for _, f := range group[1:] {
			fmt.Fprintf(b, "  - %s\n", f.oneLine(title == "Regressions", markdown))
		}
		if more := total[file] - len(group); more > 0 && file != "" {
			fmt.Fprintf(b, "  - %d more in this file\n", more)
		}
	}
	if len(shown) < len(items) {
		hint := "Use --limit 0 to see all."
		if title == "Improvements" {
			hint = "Use --format json to see all improvements."
		}
		fmt.Fprintf(b, "\n… %d of %d shown. %s\n", len(shown), len(items), hint)
	}
}

func (f Finding) oneLine(regression, markdown bool) string {
	var parts []string
	if f.Line > 0 {
		parts = append(parts, fmt.Sprintf("line %d", f.Line))
	}
	if f.Subject != "" && f.Subject != f.File {
		parts = append(parts, display(f.Subject, markdown))
	}
	parts = append(parts, display(f.readableMessage(), markdown))
	text := strings.Join(parts, " · ")
	if regression {
		text = f.badge(markdown) + " " + text
	}
	return text
}

func (f Finding) badge(markdown bool) string {
	severity := strings.ToUpper(string(f.Severity))
	if markdown {
		return "**" + severity + "**"
	}
	return "[" + severity + "]"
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
		label = f.badge(markdown) + " " + label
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
		// Without a branch to point at, there is nothing the score does not
		// already say.
		if f.DecisionLine == 0 {
			return ""
		}
		return f.Suggestion
	case "coupling-regression":
		return "Check whether you can remove one of the new dependencies."
	case "architecture.cycle":
		return "Move shared code into a module both sides can import."
	default:
		return f.Suggestion
	}
}

// Explained is the finding and its next step in the words of the text report.
func (f Finding) Explained() (message, advice string) { return f.readableMessage(), f.nextStep() }
