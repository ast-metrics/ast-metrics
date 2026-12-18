package command

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
)

type ImpactCommand struct {
	Explain         bool
	Root            string
	Files           []string
	Base            string
	Format          string
	MaxDepth, Limit int
}

func (c ImpactCommand) Execute(out io.Writer) error {
	if c.Format != "text" && c.Format != "json" {
		return fmt.Errorf("unknown format %q. Use --format text or --format json", c.Format)
	}
	if c.Limit < 0 {
		return fmt.Errorf("use a positive --limit or 0 to show everything")
	}
	result, err := architecture.FileImpact(c.Root, c.Files, c.Base, c.MaxDepth)
	if err != nil {
		return err
	}
	if c.Format == "json" {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(result)
	}
	_, err = io.WriteString(out, c.text(result))
	return err
}

func (c ImpactCommand) text(r *architecture.Impact) string {
	var b strings.Builder
	c.writeSummary(&b, r)
	c.writePaths(&b, "Tests to run", r.Tests)
	c.writePaths(&b, "Files that depend directly on the change", r.Direct)
	c.writePaths(&b, "Files that depend indirectly on the change", r.Indirect)
	if len(r.Skipped) > 0 {
		fmt.Fprintf(&b, "\nSkipped %d %s (unsupported or excluded)\n", len(r.Skipped), plural(len(r.Skipped), "file"))
		c.writeFiles(&b, r.Skipped)
	}
	if c.Limit > 0 && max(len(r.Targets), len(r.Tests), len(r.Direct), len(r.Indirect), len(r.Skipped)) > c.Limit {
		b.WriteString("\nUse --limit 0 to show all files.\n")
	}
	return b.String()
}

func (c ImpactCommand) writeSummary(b *strings.Builder, r *architecture.Impact) {
	base := c.Base
	if base == "" {
		base = "HEAD"
	}
	switch len(r.Targets) {
	case 0:
		if len(r.Skipped) > 0 {
			b.WriteString("None of the changed files could be analyzed.\n")
			return
		}
		fmt.Fprintf(b, "No changes found since %s.\n", base)
		if base == "HEAD" {
			b.WriteString("To include committed changes, try ast-metrics impact --base main.\n")
		}
		return
	case 1:
		fmt.Fprintf(b, "Potential impact of %s\n", joinImpactNames(r.Targets, ""))
	default:
		fmt.Fprintf(b, "Checking %d source files\n", len(r.Targets))
		c.writeFiles(b, r.Targets)
	}
	if r.Base != "" {
		fmt.Fprintf(b, "Compared with %s (%s)\n", base, r.Base[:min(8, len(r.Base))])
	}
	if c.MaxDepth > 0 {
		fmt.Fprintf(b, "Search limited to %d dependency %s.\n", c.MaxDepth, plural(c.MaxDepth, "step"))
	}
	c.writeOutcome(b, r)
}

func (c ImpactCommand) writeOutcome(b *strings.Builder, r *architecture.Impact) {
	if len(r.Direct)+len(r.Indirect)+len(r.Tests) == 0 {
		b.WriteString("No other files or tests appear to depend on this code.\n")
		return
	}
	if len(r.Tests) > 0 {
		b.WriteString("Suggested tests are based on dependencies. No tests were run.\n")
	} else {
		b.WriteString("No related tests found in the dependency graph.\n")
	}
	if c.Explain {
		b.WriteString("Each arrow means “depends on”.\n")
	} else {
		b.WriteString("Use --explain to see why each file is listed.\n")
	}
}

func (c ImpactCommand) visible(n int) int {
	if c.Limit > 0 {
		return min(c.Limit, n)
	}
	return n
}

func (c ImpactCommand) writeFiles(b *strings.Builder, files []string) {
	n := c.visible(len(files))
	for _, name := range files[:n] {
		fmt.Fprintf(b, "  %s\n", joinImpactNames([]string{name}, ""))
	}
	writeRemaining(b, len(files)-n)
}

func writeRemaining(b *strings.Builder, n int) {
	if n > 0 {
		fmt.Fprintf(b, "  … %d more\n", n)
	}
}

func (c ImpactCommand) writePaths(b *strings.Builder, title string, entries []architecture.ImpactPath) {
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(b, "\n%s (%d)\n", title, len(entries))
	n := c.visible(len(entries))
	for _, item := range entries[:n] {
		path := []string{item.File}
		if c.Explain {
			path = item.Path
		}
		b.WriteString("  " + joinImpactNames(path, " → "))
		if item.Snapshot == "base" {
			b.WriteString(" (dependency found before the change)")
		}
		b.WriteByte('\n')
	}
	writeRemaining(b, len(entries)-n)
}

// Git filenames can contain line breaks and terminal control characters.
func joinImpactNames(names []string, separator string) string {
	labels := make([]string, len(names))
	for i, name := range names {
		labels[i] = name
		for _, r := range name {
			if !unicode.IsPrint(r) {
				labels[i] = strconv.Quote(name)
				break
			}
		}
	}
	return strings.Join(labels, separator)
}
