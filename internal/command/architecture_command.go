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
		change, err := architecture.CheckBetween(c.Path, c.Since, c.To, c.Format == "html")
		if err != nil {
			return err
		}
		if c.Trace {
			if err := change.Trace(c.Path); err != nil {
				return err
			}
		}
		if c.Format == "html" {
			if err := change.WriteHTML(c.out); err != nil {
				return err
			}
		} else if c.Format == "markdown" {
			if _, err := io.WriteString(c.out, change.Markdown()); err != nil {
				return err
			}
		} else if c.Format == "json" {
			if err := c.json(change); err != nil {
				return err
			}
		} else {
			fmt.Fprint(c.out, change.Text())
		}
		if c.Strict && change.Broke() {
			return ErrArchitectureBroke
		}
		return nil
	}
	read, err := architecture.Read(c.Path, architecture.Options{})
	if err != nil {
		return err
	}
	if c.Format == "html" {
		_, err = io.WriteString(c.out, read.HTML)
		return err
	}
	if c.Format == "json" {
		return c.json(map[string]any{"verdict": read.Lead, "insight": read.Insight, "size": read.Size, "smells": read.Smells, "rules": read.Rules, "staleInstructions": read.Stale, "rework": read.Rework, "outdatedRules": read.Drift})
	}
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
	if rw := read.Rework; rw != nil && rw.Assisted.Written+rw.Others.Written >= 300 {
		share := func(c arch.Count) string { return fmt.Sprintf("%.1f%%", 100*float64(c.Rewritten)/float64(c.Written)) }
		fmt.Fprint(c.out, "\nLines rewritten within two weeks of being written, over the last year\n")
		if rw.Assisted.Written >= 300 && rw.Others.Written >= 300 {
			fmt.Fprintf(c.out, "  %s of the %d written by commits that name a coding assistant\n  %s of the %d written by the others\n", share(rw.Assisted), rw.Assisted.Written, share(rw.Others), rw.Others.Written)
		} else {
			all := arch.Count{Written: rw.Assisted.Written + rw.Others.Written, Rewritten: rw.Assisted.Rewritten + rw.Others.Rewritten}
			fmt.Fprintf(c.out, "  %s of the %d written\n", share(all), all.Written)
		}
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
	return nil
}

func (c *ArchitectureCommand) json(v any) error {
	encoder := json.NewEncoder(c.out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(v)
}
