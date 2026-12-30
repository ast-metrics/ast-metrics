package rattle

import (
	"sync"

	tsRattle "github.com/Halleck45/rattle-editors/tree-sitter-rattle/bindings/go"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

// grammar loads the Rattle grammar once.
var grammar = sync.OnceValue(func() *sitter.Language {
	return sitter.NewLanguage(tsRattle.Language())
})
