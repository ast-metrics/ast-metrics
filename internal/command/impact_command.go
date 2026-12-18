package command

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
)

type ImpactCommand struct {
	Explain, TestsOnly bool
	Root               string
	Files              []string
	Base               string
	Format             string
	MaxDepth, Limit    int
}

func (c ImpactCommand) Execute(out io.Writer) error {
	if c.Format != "text" && c.Format != "json" {
		return fmt.Errorf("unknown format %q. Use --format text or --format json", c.Format)
	}
	if c.TestsOnly && c.Format == "json" {
		return fmt.Errorf("--tests-only is for text output. The JSON report lists suggested tests under tests")
	}
	if c.Limit < 0 {
		return fmt.Errorf("use a positive --limit or 0 to show everything")
	}
	result, err := architecture.FileImpact(c.Root, c.Files, c.Base, c.MaxDepth, c.TestsOnly)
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
	b := &impactText{limit: c.Limit}
	c.writeSummary(b, r)
	// Keep the command visible before a long list of individual tests.
	if line := goTestCommand(r.Root, r.Tests); line != "" {
		fmt.Fprintf(b, "\nRun the affected Go packages\n  %s\n", line)
	}
	b.writePaths(c.Explain, "Tests to run", r.Tests)
	if !c.TestsOnly {
		b.writeExports(r)
		b.writePaths(c.Explain, "Files that depend directly on the change", r.Direct)
		b.writePaths(c.Explain, "Files that depend indirectly on the change", r.Indirect)
	}
	if len(r.Targets) > 1 && !c.TestsOnly {
		b.WriteString("\nSource files checked\n")
		b.writeFiles(r.Targets)
	}
	if len(r.Skipped) > 0 {
		fmt.Fprintf(b, "\nSkipped %d %s (unsupported or excluded)\n", len(r.Skipped), plural(len(r.Skipped), "file"))
		b.writeFiles(r.Skipped)
	}
	if b.truncated {
		b.WriteString("\nUse --limit 0 to show all results.\n")
	}
	return b.String()
}

func (c ImpactCommand) writeSummary(b *impactText, r *architecture.Impact) {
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
		fmt.Fprintf(b, "Potential impact of %s\n", printablePath(r.Targets[0]))
	default:
		fmt.Fprintf(b, "Potential impact of %d source files\n", len(r.Targets))
	}
	if r.Base != "" {
		fmt.Fprintf(b, "Compared with %s (%s)\n", base, r.Base[:min(8, len(r.Base))])
	}
	if c.MaxDepth > 0 {
		fmt.Fprintf(b, "Search limited to %d dependency %s.\n", c.MaxDepth, plural(c.MaxDepth, "step"))
	}
	c.writeOutcome(b, r)
}

func (c ImpactCommand) writeOutcome(b *impactText, r *architecture.Impact) {
	if !c.TestsOnly && len(r.Direct)+len(r.Indirect)+len(r.Tests) == 0 {
		b.WriteString("No other files or tests appear to depend on this code.\n")
		return
	}
	if len(r.Tests) > 0 {
		b.WriteString("Tests suggested from static dependencies. No tests were run.\n")
	} else {
		b.WriteString("No related tests found in the dependency graph.\n")
		if c.TestsOnly {
			return
		}
	}
	if c.Explain {
		b.WriteString("Each arrow means “depends on”. Dynamic calls may be missing.\n")
	} else {
		b.WriteString("Use --explain to see why each file is listed.\n")
	}
}
