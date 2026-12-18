package command

import (
	"fmt"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
)

func (b *impactText) writeGoExports(r *architecture.Impact) {
	if len(r.GoExportsSkipped) > 0 {
		b.WriteString("\nCould not check Go declarations in these directories\n")
		b.writeFiles(r.GoExportsSkipped)
	}
	if len(r.GoExports) == 0 {
		return
	}
	title := "Exported Go declarations"
	if r.Base != "" {
		title = "Changes to exported Go declarations"
	}
	fmt.Fprintf(b, "\n%s (%d)\n", title, len(r.GoExports))
	n := b.visible(len(r.GoExports))
	actions := map[string]string{"added": "Added ", "changed": "Changed ", "removed": "Removed "}
	for _, item := range r.GoExports[:n] {
		action := actions[item.Change]
		location := fmt.Sprintf("%s:%d", printablePath(item.File), item.Line)
		if item.Change == "removed" {
			location += " in base"
		}
		fmt.Fprintf(b, "  %s%s %s  %s\n", action, item.Kind, item.Name, location)
	}
	writeRemaining(b, len(r.GoExports)-n)
}
