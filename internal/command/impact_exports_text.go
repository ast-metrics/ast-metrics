package command

import (
	"fmt"

	"github.com/ast-metrics/ast-metrics/internal/architecture"
)

func (b *impactText) writeExports(r *architecture.Impact) {
	b.writeLanguage("Go", "directories", r.Base, r.GoExports, r.GoExportsSkipped)
	b.writeLanguage("TypeScript", "files", r.Base, r.TypeScriptExports, r.TypeScriptExportsSkipped)
}

func (b *impactText) writeLanguage(language, units, base string, exports []architecture.Export, skipped []string) {
	if len(skipped) > 0 {
		fmt.Fprintf(b, "\nCould not check %s declarations in these %s\n", language, units)
		b.writeFiles(skipped)
	}
	if len(exports) == 0 {
		return
	}
	title := "Exported " + language + " declarations"
	if base != "" {
		title = "Changes to exported " + language + " declarations"
	}
	fmt.Fprintf(b, "\n%s (%d)\n", title, len(exports))
	n := b.visible(len(exports))
	actions := map[string]string{"added": "Added ", "changed": "Changed ", "removed": "Removed "}
	for _, item := range exports[:n] {
		action := actions[item.Change]
		location := fmt.Sprintf("%s:%d", printablePath(item.File), item.Line)
		if item.Change == "removed" {
			location += " in base"
		}
		fmt.Fprintf(b, "  %s%s %s  %s\n", action, item.Kind, printablePath(item.Name), location)
	}
	writeRemaining(b, len(exports)-n)
}
