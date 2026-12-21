package review

import (
	"fmt"
	"strings"
)

func (r *Result) writeParseErrors(b *strings.Builder, limit int, markdown bool) {
	if len(r.ParseErrors) == 0 {
		return
	}
	b.WriteString("\nCheck the syntax in these files, then run review again. Their metrics were skipped.\n\n")
	for i, path := range r.ParseErrors {
		if limit > 0 && i >= limit {
			fmt.Fprintf(b, "- ... and %d more (use --limit 0 to see all)\n", len(r.ParseErrors)-limit)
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

// Headline sums up the review in a few words.
func (r *Result) Headline() string {
	switch {
	case r.Gate == "failed":
		return "Review failed · " + counted(len(r.Regressions), "regression")
	case len(r.ParseErrors) > 0:
		return "Review incomplete · " + counted(len(r.ParseErrors), "file") + " could not be parsed"
	case len(r.Regressions) > 0:
		return counted(len(r.Regressions), "regression") + " to review" + r.spread()
	case r.Summary.FilesChanged+r.Summary.FilesAdded+r.Summary.FilesDeleted == 0 && len(r.Improvements) == 0:
		return "No changes found in the files reviewed"
	default:
		return "No new or worsened issues found"
	}
}

// spread tells over how many files the regressions are, when it says more than
// their count.
func (r *Result) spread() string {
	files := map[string]bool{}
	for _, f := range r.Regressions {
		files[f.File] = true
	}
	if len(files) < 2 || len(files) == len(r.Regressions) {
		return ""
	}
	return fmt.Sprintf(", in %d files", len(files))
}

// Stats says what was compared, and how many files changed.
func (r *Result) Stats() string {
	if r.BaseRef == "" {
		return r.FileCounts()
	}
	return strings.Join(append([]string{"Compared with " + r.BaseRef}, r.fileCounts()...), " · ")
}

// FileCounts says how many files were modified, added and deleted.
func (r *Result) FileCounts() string {
	return strings.Join(r.fileCounts(), " · ")
}

func (r *Result) fileCounts() []string {
	s := r.Summary
	var parts []string
	if s.FilesChanged > 0 {
		parts = append(parts, fmt.Sprintf("%d modified", s.FilesChanged))
	}
	if s.FilesAdded > 0 {
		parts = append(parts, fmt.Sprintf("%d added", s.FilesAdded))
	}
	if s.FilesDeleted > 0 {
		parts = append(parts, fmt.Sprintf("%d deleted", s.FilesDeleted))
	}
	return parts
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

func (r *Result) writeCycles(b *strings.Builder, limit int, markdown bool) {
	for _, f := range shortlist(r.Regressions, limit) {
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
	b.WriteString(r.Headline() + "\n")
	for _, line := range []string{r.Stats(), r.breakdown()} {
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

func display(s string, markdown bool) string {
	if markdown {
		return escapeMarkdown(s)
	}
	return s
}

// escapeMarkdown neutralizes characters that could open an HTML tag or break
// a table cell. A lone ">" (e.g. in "8 -> 15") is harmless and kept as-is.
func escapeMarkdown(s string) string {
	replacer := strings.NewReplacer("<", "\\<", "|", "\\|")
	return replacer.Replace(s)
}
