package command

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
)

// ArchitectureCommand says the architecture of a project in a terminal,
// or what a change does to it. It reads the imports only, so it answers in
// the time a coding agent can afford after every change.
type ArchitectureCommand struct {
	Path  string
	Trace bool
	// Since names a revision: the command then says what the code as it
	// stands, uncommitted work included, changed since.
	Since string
	To    string
	// An empty format uses the output extension, or text for stdout.
	Output string
	Format string
	// Strict makes the command fail when the change made things worse.
	Strict bool
	out    io.Writer
}

func NewArchitectureCommand(path string, out io.Writer) *ArchitectureCommand {
	return &ArchitectureCommand{Path: path, out: out}
}

// ErrArchitectureBroke is returned in strict mode when a change closes a
// cycle or adds to the dependencies against the layers.
var ErrArchitectureBroke = fmt.Errorf("the change makes the architecture worse")

func (c *ArchitectureCommand) render() error {
	if c.Format == "svg" || c.Format == "mermaid" {
		diagram, err := architecture.Diagram(c.Path, c.Format)
		if err != nil {
			return err
		}
		_, err = io.WriteString(c.out, diagram)
		return err
	}
	if c.Since != "" {
		return c.renderChange()
	}
	read, err := architecture.Read(c.Path, architecture.Options{})
	if err != nil {
		return err
	}
	switch c.Format {
	case "html":
		_, err = io.WriteString(c.out, read.HTML)
		return err
	case "json":
		return c.json(map[string]any{"verdict": read.Lead, "insight": read.Insight, "size": read.Size, "smells": read.Smells, "rules": read.Rules, "staleInstructions": read.Stale, "rework": read.Rework, "outdatedRules": read.Drift})
	}
	c.text(read)
	return nil
}

// renderChange says what changed since a revision.
func (c *ArchitectureCommand) renderChange() error {
	change, err := architecture.CheckBetween(c.Path, c.Since, c.To, c.Format == "html")
	if err != nil {
		return err
	}
	if c.Trace {
		if err := change.Trace(c.Path); err != nil {
			return err
		}
	}
	switch c.Format {
	case "html":
		err = change.WriteHTML(c.out)
	case "markdown":
		_, err = io.WriteString(c.out, change.Markdown())
	case "json":
		err = c.json(change)
	default:
		_, err = io.WriteString(c.out, change.Text())
	}
	if err != nil {
		return err
	}
	if c.Strict && change.Broke() {
		return ErrArchitectureBroke
	}
	return nil
}

// text writes the architecture for a terminal.
func (c *ArchitectureCommand) text(read *architecture.Report) {
	fmt.Fprintf(c.out, "%s", read.Lead)
	if read.Insight != "" {
		fmt.Fprintf(c.out, " %s", read.Insight)
	}
	fmt.Fprintf(c.out, "\n%s\n\n%s", read.Size, read.Map)
	if len(read.Smells) > 0 {
		fmt.Fprint(c.out, "\nArchitecture smells\n")
		for _, smell := range read.Smells {
			fmt.Fprintf(c.out, "  %s: %s\n", smell.Kind, smell.Text)
		}
	}
	if read.Rework != nil {
		c.rework(read.Rework.Assisted, read.Rework.Others)
	}
	if len(read.Stale) > 0 {
		fmt.Fprint(c.out, "\nInstructions for coding assistants that name what is gone\n")
		for _, stale := range read.Stale {
			fmt.Fprintf(c.out, "  %s:%d names %s, which is not there\n", stale.File, stale.Line, stale.Path)
		}
	}
	for _, drift := range read.Drift {
		fmt.Fprintf(c.out, "\nThe architecture rules pasted in %s:%d are behind the code\n", drift.File, drift.Line)
		for _, change := range drift.Changes {
			fmt.Fprintf(c.out, "  %s\n", strings.ReplaceAll(change, "`", ""))
		}
	}
}

// rework says how much of the code was rewritten soon after it was written.
// Under 300 lines, a share means nothing.
func (c *ArchitectureCommand) rework(assisted, others arch.Count) {
	all := arch.Count{Written: assisted.Written + others.Written, Rewritten: assisted.Rewritten + others.Rewritten}
	if all.Written < 300 {
		return
	}
	share := func(c arch.Count) string { return fmt.Sprintf("%.1f%%", 100*float64(c.Rewritten)/float64(c.Written)) }
	fmt.Fprint(c.out, "\nLines rewritten within two weeks of being written, over the last year\n")
	if assisted.Written < 300 || others.Written < 300 {
		fmt.Fprintf(c.out, "  %s of the %d written\n", share(all), all.Written)
		return
	}
	fmt.Fprintf(c.out, "  %s of the %d written by commits that name a coding assistant\n  %s of the %d written by the others\n", share(assisted), assisted.Written, share(others), others.Written)
}

func (c *ArchitectureCommand) json(v any) error {
	encoder := json.NewEncoder(c.out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}
