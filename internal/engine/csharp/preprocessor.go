package csharp

import (
	"regexp"

	Treesitter "github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// conditionalDirective is a line that only tells the compiler which code to
// keep. The grammar reads one between statements or members, but not in the
// middle of an expression or of an else-if chain, where C# allows it too.
var conditionalDirective = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*(?:if|elif|else|endif)\b[^\r\n]*`)

// parseSource parses a C# file. When the grammar stumbles on it, the file is
// parsed again without its conditional directives: one the grammar cannot place
// makes it give up on the rest of the class, and every method below would be
// lost. The directives are replaced by as many spaces, so that the tree still
// points into src. The reading that leaves the least code aside is kept.
func parseSource(adapter *TreeSitterAdapter, src []byte) (*Treesitter.Parsed, error) {
	parsed, err := Treesitter.Parse(adapter, src)
	if err != nil || !parsed.Root.HasError() || !conditionalDirective.Match(src) {
		return parsed, err
	}
	unread := unreadBytes(parsed.Root)
	parsed.Close()

	masked := conditionalDirective.ReplaceAllFunc(src, func(line []byte) []byte {
		blank := make([]byte, len(line))
		for i := range blank {
			blank[i] = ' '
		}
		return blank
	})
	again, err := Treesitter.Parse(adapter, masked)
	if err == nil && unreadBytes(again.Root) < unread {
		return again, nil
	}
	if err == nil {
		again.Close()
	}
	return Treesitter.Parse(adapter, src)
}

// unreadBytes counts the source the grammar could not place.
func unreadBytes(n *sitter.Node) uint {
	if n == nil || !n.HasError() {
		return 0
	}
	if n.IsError() {
		return n.EndByte() - n.StartByte()
	}
	var total uint
	for i := uint(0); i < n.ChildCount(); i++ {
		total += unreadBytes(n.Child(i))
	}
	return total
}
