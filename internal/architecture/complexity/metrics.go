// Package complexity compares the scores of functions in edited files.
package complexity

import (
	"path"
	"strings"

	metric "github.com/ast-metrics/ast-metrics/internal/analyzer/complexity"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/cpp"
	"github.com/ast-metrics/ast-metrics/internal/engine/csharp"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/ast-metrics/ast-metrics/internal/engine/java"
	"github.com/ast-metrics/ast-metrics/internal/engine/php"
	"github.com/ast-metrics/ast-metrics/internal/engine/python"
	"github.com/ast-metrics/ast-metrics/internal/engine/ruby"
	"github.com/ast-metrics/ast-metrics/internal/engine/rust"
	"github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	"github.com/ast-metrics/ast-metrics/internal/engine/typescript"
	"github.com/ast-metrics/ast-metrics/pb"
)

type Score struct {
	Steps                       []treesitter.CognitiveStep
	Branches                    []branch
	Line, Cognitive, Cyclomatic int
}

type functions map[string]*Score

func adapter(name string, src []byte) treesitter.LangAdapter {
	switch strings.ToLower(path.Ext(name)) {
	case ".go":
		return golang.NewTreeSitterAdapter(src)
	case ".ts", ".tsx":
		return typescript.AdapterForFile(name, src)
	case ".py":
		return python.NewTreeSitterAdapter(src)
	case ".rb":
		return ruby.NewTreeSitterAdapter(src)
	case ".php":
		return php.NewTreeSitterAdapter(src)
	case ".rs":
		return rust.NewTreeSitterAdapter(src)
	case ".cs":
		return csharp.NewTreeSitterAdapter(src)
	case ".java":
		return java.NewTreeSitterAdapter(src)
	case ".cc", ".cpp", ".cxx", ".h", ".hh", ".hpp", ".hxx":
		return cpp.NewTreeSitterAdapter(src)
	}
	return nil
}

// Parse one revision in memory. An invalid tree must not look like a set
// of deletions or a decrease in complexity.
func measure(name string, src []byte) functions {
	ad := adapter(name, src)
	if ad == nil {
		return nil
	}
	if _, ok := ad.(*cpp.TreeSitterAdapter); ok {
		src = cpp.MaskSpecifierMacros(src)
		ad = cpp.NewTreeSitterAdapter(src)
	}
	tree, err := treesitter.Parse(ad, src)
	if err != nil {
		return nil
	}
	defer tree.Close()
	if tree.Root.HasError() {
		return nil
	}
	visitor := treesitter.NewVisitor(ad, name, src)
	visitor.CognitiveSteps = make(map[*pb.StmtFunction][]treesitter.CognitiveStep)
	visitor.VisitWithMetrics(tree.Root)
	file := visitor.Result()
	scores := functions{}
	for _, fn := range engine.GetFunctionsOutsideClassesInFile(file) {
		scores.add("", fn, visitor.CognitiveSteps[fn])
	}
	for _, class := range engine.GetClassesInFile(file) {
		for _, fn := range class.GetStmts().GetStmtFunction() {
			scores.add(class.GetName().GetShort()+"::", fn, visitor.CognitiveSteps[fn])
		}
	}
	return scores
}

func (scores functions) add(scope string, fn *pb.StmtFunction, steps []treesitter.CognitiveStep) {
	name := fn.GetName().GetShort()
	if name == "" || fn.CognitiveComplexity == nil {
		return
	}
	key := scope + name
	if _, seen := scores[key]; seen {
		// Overloads and repeated declarations cannot be matched by name alone.
		scores[key] = nil
		return
	}
	var visitor metric.CyclomaticComplexityVisitor
	scores[key] = &Score{Line: int(fn.GetLocation().GetStartLine()), Cognitive: int(fn.GetCognitiveComplexity()), Cyclomatic: 1 + int(visitor.DecisionPoints(fn.Stmts)), Steps: steps, Branches: branches(fn)}
}

// Focus returns the most cognitively complex unambiguous function in a file.
func Focus(file string, src []byte) (string, *Score) {
	var name string
	var best *Score
	for key, s := range measure(file, src) {
		if s != nil && (best == nil || s.Cognitive > best.Cognitive || s.Cognitive == best.Cognitive && (s.Cyclomatic > best.Cyclomatic || s.Cyclomatic == best.Cyclomatic && key < name)) {
			name, best = key, s
		}
	}
	return name, best
}
