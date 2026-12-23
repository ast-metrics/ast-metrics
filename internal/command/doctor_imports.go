package command

import (
	"fmt"

	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

func describeImports(b *strings.Builder, r *repo.Repo) error {
	g, err := r.Tree()
	if err != nil {
		return fmt.Errorf("cannot inspect imports: %w", err)
	}
	fmt.Fprintf(b, "\nDependencies across the project (%d source files)\n", len(g.Files))
	if len(g.Files) == 0 {
		b.WriteString("  No supported source files found.\n")
		return nil
	}
	samples := externalImports(g)
	if len(samples) == 0 {
		b.WriteString("  No external or unresolved imports detected.\n")
		return nil
	}
	b.WriteString("  These imports have no local match. Third-party packages are expected here.\n")
	for _, line := range samples[:min(8, len(samples))] {
		fmt.Fprintln(b, "  "+line)
	}
	if len(samples) > 8 {
		fmt.Fprintf(b, "  … %d more imports\n", len(samples)-8)
	}
	return nil
}

// Choose the first referring file for each library in sorted file order.
// The graph cannot reliably distinguish a missing file from a dependency.
func externalImports(g *codegraph.Graph) []string {
	seen := map[string]bool{}
	var samples, extra []string
	for _, file := range g.Files {
		// Spread the short preview across files before showing multiple
		// imports from a single source file.
		first := true
		for _, name := range g.Libraries[file.Path] {
			if seen[name] || g.Standard[name] {
				continue
			}
			seen[name] = true
			line := fmt.Sprintf("%q in %q", name, file.Path)
			if first {
				samples = append(samples, line)
				first = false
			} else {
				extra = append(extra, line)
			}
		}
	}
	return append(samples, extra...)
}
