package command

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
)

// Track truncation as each visible section is rendered. A hidden section
// must never trigger the hint to increase the display limit.
type impactText struct {
	strings.Builder
	limit     int
	truncated bool
}

func (b *impactText) visible(n int) int {
	if b.limit > 0 {
		return min(b.limit, n)
	}
	return n
}

func (b *impactText) writeFiles(files []string) {
	n := b.visible(len(files))
	for _, name := range files[:n] {
		fmt.Fprintf(b, "  %s\n", printablePath(name))
	}
	writeRemaining(b, len(files)-n)
}

func writeRemaining(b *impactText, n int) {
	if n > 0 {
		b.truncated = true
		fmt.Fprintf(b, "  … %d more\n", n)
	}
}

func (b *impactText) writePaths(explain bool, title string, entries []architecture.ImpactPath) {
	if len(entries) == 0 {
		return
	}
	fmt.Fprintf(b, "\n%s (%d)\n", title, len(entries))
	n := b.visible(len(entries))
	for _, item := range entries[:n] {
		path := []string{item.File}
		if explain {
			path = item.Path
		}
		b.WriteString("  " + dependencyChain(path))
		if item.Snapshot == "base" {
			b.WriteString(" (dependency found before the change)")
		}
		if !explain && len(item.PackageImports) > 0 {
			b.WriteString(" (possible match via Go package)")
		}
		b.WriteByte('\n')
		if explain {
			for _, step := range item.PackageImports {
				fmt.Fprintf(b, "    %s imports package %s. The exact file is uncertain.\n", printablePath(step.From), printablePath(step.Directory))
			}
		}
	}
	writeRemaining(b, len(entries)-n)
}

// Git filenames can contain line breaks and terminal control characters.
func printablePath(name string) string {
	for _, r := range name {
		if !unicode.IsPrint(r) {
			return strconv.Quote(name)
		}
	}
	return name
}

// The graph owns these paths. Keep its original names intact for JSON.
func dependencyChain(names []string) string {
	labels := make([]string, len(names))
	for i, name := range names {
		labels[i] = printablePath(name)
	}
	return strings.Join(labels, " → ")
}
