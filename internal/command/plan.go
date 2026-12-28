package command

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
	"github.com/ast-metrics/ast-metrics/internal/file"
)

type PlanCommand struct {
	Root, Format, Output string
	Limit                int
	// Explain adds how the priorities are computed.
	Explain bool
}

func (c PlanCommand) Execute(out io.Writer) error {
	format := c.Format
	if format == "" {
		format = "text"
		if c.Output != "" && c.Output != "-" {
			format = map[string]string{".json": "json", ".txt": "text", ".md": "markdown"}[strings.ToLower(filepath.Ext(c.Output))]
		}
	}
	if format != "text" && format != "markdown" && format != "json" {
		if c.Format == "" {
			return fmt.Errorf("cannot save the plan to %q. Use a file ending in .txt, .md or .json", c.Output)
		}
		return fmt.Errorf("unknown format %q. Use --format text, markdown or json", c.Format)
	}
	cfg, err := projectSettings("")
	if err != nil {
		return err
	}
	// Patterns apply to paths inside the analyzed directory: from anywhere
	// else, an absolute path such as /var/www/app would match "/var/".
	here, err := filepath.Abs(c.Root)
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(here); err == nil {
		here = real
	}
	p, err := architecture.RefactoringPlan(c.Root, c.Limit, file.Excluder(cfg.ExcludePatterns, here))
	if err != nil {
		return err
	}
	var b strings.Builder
	if format == "json" {
		enc := json.NewEncoder(&b)
		enc.SetIndent("", "  ")
		if err := enc.Encode(p); err != nil {
			return err
		}
	} else {
		writePlan(&b, p, format == "markdown")
		if c.Explain {
			writePriorities(&b, format == "markdown")
		} else if len(p.Items) > 0 && format == "text" {
			next, err := filepath.Rel(here, filepath.Join(p.Root, filepath.FromSlash(p.Items[0].File)))
			if err != nil {
				next = p.Items[0].File
			}
			fmt.Fprintf(&b, "\nBefore you edit, see what depends on the first one\n  ast-metrics impact %s\n\nUse --explain to see how priorities are computed.\n", shellWord(filepath.ToSlash(next)))
		}
	}
	if c.Output == "" || c.Output == "-" {
		_, err = io.WriteString(out, b.String())
		return err
	}
	if err := os.WriteFile(c.Output, []byte(b.String()), 0644); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Saved %s\n", c.Output)
	return err
}

var plainWord = regexp.MustCompile(`^[\w./@%+=:,][\w./@%+=:,-]*$`)

// shellWord writes a path so that a shell reads it as one word.
func shellWord(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	if strings.HasPrefix(s, "-") {
		s = "./" + s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func writePlan(b *strings.Builder, p *architecture.Plan, md bool) {
	title, heading := "", ""
	if md {
		title, heading = "# ", "## "
	}
	code := func(s string) string {
		s = strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return '�'
			}
			return r
		}, s)
		if !md {
			return s
		}
		fence := "`"
		for strings.Contains(s, fence) {
			fence += "`"
		}
		return fence + " " + s + " " + fence
	}
	fmt.Fprintf(b, "%sRefactoring plan\n\nShowing %d of %d candidates across %d source files.\n", title, len(p.Items), p.Candidates, p.Files)
	if !p.History {
		fmt.Fprintln(b, "No recent Git history available. Activity and author concentration are excluded.")
	}
	if n := len(p.Unmeasured); n > 0 {
		fmt.Fprintf(b, "%d files could not be read or parsed, and their functions are not ranked: %s", n, code(p.Unmeasured[0]))
		if n > 1 {
			fmt.Fprintf(b, " and %d more", n-1)
		}
		fmt.Fprintln(b, ".")
	}
	if len(p.Items) == 0 {
		fmt.Fprintln(b, "No component cycle or measured function reached the selection threshold (5 cognitive or 6 cyclomatic).")
		return
	}
	for i, x := range p.Items {
		loc := x.File
		if x.Line > 0 {
			loc += fmt.Sprintf(":%d", x.Line)
		}
		fmt.Fprintf(b, "\n%s%d. %s\n\n%s\n\n- Priority %d points · estimated effort %s\n", heading, i+1, code(loc), x.Action, x.Points, x.Effort)
		if x.Function != "" {
			fmt.Fprintf(b, "- %s · cognitive %d · cyclomatic %d\n", code(x.Function), x.Cognitive, x.Cyclomatic)
		}
		if x.CycleTarget != "" {
			fmt.Fprintf(b, "- Import inside a component cycle → %s\n", code(x.CycleTarget))
		}
		fmt.Fprintf(b, "- Direct imports from %d source and %d test files\n", x.Importers, x.Tests)
		if p.History {
			fmt.Fprintf(b, "- Commits in the past year: %d", x.Commits)
			if x.Commits > 0 {
				fmt.Fprintf(b, " · most frequent author: %d%%", x.TopShare)
			}
			fmt.Fprintln(b)
		}
	}
}

func writePriorities(b *strings.Builder, md bool) {
	heading := ""
	if md {
		heading = "## "
	}
	fmt.Fprintf(b, "\n%sHow priorities work\n\n", heading)
	fmt.Fprintln(b, "Add cognitive complexity (up to 25), decision points (10), commits (20) and importing source files (15). Add 10 for a cycle, 6 for no direct test imports and 5 for one author making at least 80% of 5 or more commits.")
	fmt.Fprintln(b, "Effort is a rough estimate based on branching, dependencies and cycles. Direct imports do not measure test coverage.")
}
