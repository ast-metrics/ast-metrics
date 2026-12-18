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
	Root            string
	Files           []string
	Base            string
	Format          string
	MaxDepth, Limit int
}

func (c ImpactCommand) Execute(out io.Writer) error {
	if c.Format != "text" && c.Format != "json" {
		return fmt.Errorf("unknown format %q: text or json", c.Format)
	}
	if c.Limit < 0 {
		return fmt.Errorf("limit must be non-negative")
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

func (c ImpactCommand) text(result *architecture.Impact) string {
	var text strings.Builder
	c.writeSummary(&text, result)
	c.writePaths(&text, "Direct dependents", result.Direct)
	c.writePaths(&text, "Indirect dependents", result.Indirect)
	c.writePaths(&text, "Tests to consider", result.Tests)
	if len(result.Skipped) > 0 {
		fmt.Fprintf(&text, "\nOutside the source graph: %s\n", c.list(result.Skipped))
	}
	return text.String()
}

func (c ImpactCommand) list(files []string) string {
	if c.Limit > 0 && len(files) > c.Limit {
		return fmt.Sprintf("%s … %d more (--limit 0 lists all)", joinImpactNames(files[:c.Limit], ", "), len(files)-c.Limit)
	}
	return joinImpactNames(files, ", ")
}

func (c ImpactCommand) writeSummary(text *strings.Builder, result *architecture.Impact) {
	if len(result.Targets) == 0 {
		text.WriteString("No changed source files found.\n")
	} else {
		fmt.Fprintf(text, "Potential impact · %s\n", c.list(result.Targets))
		fmt.Fprintf(text, "Direct %d · Indirect %d · Tests to consider %d\n", len(result.Direct), len(result.Indirect), len(result.Tests))
		text.WriteString("Each arrow points to a static dependency. Tests have not been run.\n")
		if c.MaxDepth > 0 {
			fmt.Fprintf(text, "Maximum dependency depth %d.\n", c.MaxDepth)
		}
	}
}

func (c ImpactCommand) writePaths(text *strings.Builder, title string, entries []architecture.ImpactPath) {
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(text, "\n%s\n", title)
	for i, item := range entries {
		if c.Limit > 0 && i >= c.Limit {
			fmt.Fprintf(text, "  … %d more (--limit 0 lists all)\n", len(entries)-i)
			break
		}
		text.WriteString("  " + joinImpactNames(item.Path, " → "))
		if item.Snapshot == "base" {
			text.WriteString(" (base revision)")
		}
		text.WriteByte('\n')
	}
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
