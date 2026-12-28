package architecture

import (
	"path"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
)

// Export describes a declaration, not a verdict on source compatibility.
// Removed declarations point to the base, all others to the working tree.
type Export struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Change string `json:"change,omitempty"`
}

type declaration struct {
	Export
	signature string
}

type declarations map[string]declaration

// Keep the existing Go result type available to callers.
type GoExport = Export

// A language defines how far a failed parse can invalidate a result.
// Go declarations can move between files in a package without changing
// their identity. A TypeScript export belongs to a single module.
type exportLanguage struct {
	matches func(codegraph.File) bool
	scope   func(string) string
	read    func(declarations, string, []byte) bool
}

var goAPI = exportLanguage{
	matches: func(f codegraph.File) bool {
		return strings.HasSuffix(f.Path, ".go") && !strings.HasSuffix(f.Path, "_test.go")
	},
	scope: path.Dir,
	read:  declarations.read,
}

var typeScriptAPI = exportLanguage{
	matches: func(f codegraph.File) bool {
		return !f.Test && (strings.HasSuffix(f.Path, ".ts") || strings.HasSuffix(f.Path, ".tsx"))
	},
	scope: func(file string) string { return file },
	read:  declarations.readTypeScript,
}
