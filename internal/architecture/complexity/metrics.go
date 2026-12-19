// Package complexity compares the scores of functions in edited files.
package complexity

import (
	"cmp"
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
	scores := functions{}
	if !each(name, src, scores.add) {
		return nil
	}
	return scores
}

// Measure scores the functions of a file by name, Class::method for a method.
// A name declared twice has a nil score. Nil when the file cannot be parsed.
func Measure(name string, src []byte) map[string]*Score { return measure(name, src) }

// each visits the scored functions of a file. False when it cannot be parsed.
func each(name string, src []byte, visit func(key string, score *Score)) bool {
	ad := adapter(name, src)
	if ad == nil {
		return false
	}
	if _, ok := ad.(*cpp.TreeSitterAdapter); ok {
		src = cpp.MaskSpecifierMacros(src)
		ad = cpp.NewTreeSitterAdapter(src)
	}
	tree, err := treesitter.Parse(ad, src)
	if err != nil {
		return false
	}
	defer tree.Close()
	if tree.Root.HasError() {
		return false
	}
	visitor := treesitter.NewVisitor(ad, name, src)
	visitor.CognitiveSteps = make(map[*pb.StmtFunction][]treesitter.CognitiveStep)
	visitor.VisitWithMetrics(tree.Root)
	file := visitor.Result()
	give := func(scope string, fn *pb.StmtFunction) {
		if s := score(fn, visitor.CognitiveSteps[fn]); s != nil {
			visit(scope+fn.GetName().GetShort(), s)
		}
	}
	for _, fn := range engine.GetFunctionsOutsideClassesInFile(file) {
		give("", fn)
	}
	for _, class := range engine.GetClassesInFile(file) {
		for _, fn := range class.GetStmts().GetStmtFunction() {
			give(class.GetName().GetShort()+"::", fn)
		}
	}
	return true
}

func (scores functions) add(key string, s *Score) {
	if _, seen := scores[key]; seen {
		// Overloads and repeated declarations cannot be matched by name alone.
		scores[key] = nil
		return
	}
	scores[key] = s
}

func score(fn *pb.StmtFunction, steps []treesitter.CognitiveStep) *Score {
	if fn.GetName().GetShort() == "" || fn.CognitiveComplexity == nil {
		return nil
	}
	var visitor metric.CyclomaticComplexityVisitor
	return &Score{Line: int(fn.GetLocation().GetStartLine()), Cognitive: int(fn.GetCognitiveComplexity()), Cyclomatic: 1 + int(visitor.DecisionPoints(fn.Stmts)), Steps: steps, Branches: branches(fn)}
}

// Focus returns the most cognitively complex function of a file, overloads
// included: one revision needs no name to match. The last result is false
// when the file could not be parsed.
func Focus(file string, src []byte) (string, *Score, bool) {
	var name string
	var best *Score
	parsed := each(file, src, func(key string, s *Score) {
		if best == nil || cmp.Or(cmp.Compare(s.Cognitive, best.Cognitive), cmp.Compare(s.Cyclomatic, best.Cyclomatic), cmp.Compare(name, key), cmp.Compare(best.Line, s.Line)) > 0 {
			name, best = key, s
		}
	})
	return name, best, parsed
}
