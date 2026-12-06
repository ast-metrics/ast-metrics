package ruby

import (
	"sync"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tsRuby "github.com/tree-sitter/tree-sitter-ruby/bindings/go"
)

// grammar loads the Ruby grammar once. Both the parsers and the node type
// tables ask for it, and each load crosses into C.
var grammar = sync.OnceValue(func() *sitter.Language {
	return sitter.NewLanguage(tsRuby.Language())
})
