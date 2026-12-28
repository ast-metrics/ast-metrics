package command

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (c ArchitectureCommand) format() (string, error) {
	if c.Trace && c.To == "" {
		return "", fmt.Errorf("--trace needs --since and --to")
	}
	if c.To != "" && c.Since == "" {
		return "", fmt.Errorf("--to needs a starting revision. Try ast-metrics arch --since main --to HEAD")
	}
	format := c.Format
	if format == "" {
		if c.Output == "" || c.Output == "-" {
			format = "text"
		} else {
			formats := map[string]string{".md": "markdown", ".txt": "text", ".json": "json", ".svg": "svg", ".mmd": "mermaid", ".mermaid": "mermaid", ".html": "html"}
			format = formats[strings.ToLower(filepath.Ext(c.Output))]
			if format == "" {
				return "", fmt.Errorf("cannot infer the format of %q. Use --format or a file ending in .svg, .mmd, .html, .md, .json or .txt", c.Output)
			}
		}
	}
	switch format {
	case "text", "json", "html":
	case "markdown":
		if c.Since == "" {
			return "", fmt.Errorf("Markdown summarizes changes. Try ast-metrics arch --since main -o changes.md")
		}
	case "svg", "mermaid":
		if c.Since != "" {
			return "", fmt.Errorf("--since compares revisions in text, HTML, Markdown or JSON. Remove --since to export the current map")
		}
	default:
		return "", fmt.Errorf("unknown format %q. Use text, json, markdown, svg, mermaid or html", format)
	}
	if c.Strict && c.Since == "" {
		return "", fmt.Errorf("--strict needs a revision. Try ast-metrics arch --since HEAD --strict")
	}
	return format, nil
}

// Render before opening the destination so an invalid revision or missing
// project cannot truncate a previous export. Strict failures still report.
func (c ArchitectureCommand) Execute() error {
	format, err := c.format()
	if err != nil {
		return err
	}
	c.Format = format
	if c.Output == "" || c.Output == "-" {
		return c.render()
	}
	var buf bytes.Buffer
	status := c.out
	c.out = &buf
	err = c.render()
	if err != nil && err != ErrArchitectureBroke {
		return err
	}
	if e := os.WriteFile(c.Output, buf.Bytes(), 0644); e != nil {
		return fmt.Errorf("cannot save the architecture report: %w", e)
	}
	fmt.Fprintf(status, "Saved %s\n", c.Output)
	return err
}
