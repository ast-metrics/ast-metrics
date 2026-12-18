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
