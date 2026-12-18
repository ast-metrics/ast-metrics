package typescript

import (
	"sync"

	Treesitter "github.com/ast-metrics/ast-metrics/internal/engine/treesitter"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tsTypescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

// TypeScript and TSX assign different numeric IDs to syntax nodes.
// Bind every lookup table to the grammar that produced the tree.
var grammar = sync.OnceValue(func() *sitter.Language {
	return sitter.NewLanguage(tsTypescript.LanguageTSX())
})
var plainGrammar = sync.OnceValue(func() *sitter.Language {
	return sitter.NewLanguage(tsTypescript.LanguageTypescript())
})

type syntaxTables struct {
	language                                func() *sitter.Language
	modules, classes, interfaces, functions *Treesitter.TypeSet
	decisions                               *Treesitter.DecisionSpec
	statements                              *Treesitter.StatementSpec
}

func tablesFor(language func() *sitter.Language) *syntaxTables {
	types := func(names ...string) *Treesitter.TypeSet {
		return &Treesitter.TypeSet{Language: language, Types: names}
	}
	return &syntaxTables{
		language:   language,
		modules:    types("program"),
		classes:    types("class_declaration", "abstract_class_declaration", "enum_declaration"),
		interfaces: types("interface_declaration"),
		functions:  types("function_declaration", "method_definition", "generator_function_declaration", "arrow_function"),
		decisions:  tsDecisions(language),
		statements: tsStatements(language),
	}
}

var plainTables, jsxTables = tablesFor(plainGrammar), tablesFor(grammar)

func (a *TreeSitterAdapter) syntax() *syntaxTables {
	if a.plain {
		return plainTables
	}
	return jsxTables
}
