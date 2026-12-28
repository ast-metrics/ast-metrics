package complexity

import (
	"cmp"
	"slices"

	"github.com/ast-metrics/ast-metrics/pb"
)

type branch struct {
	Line int
	Kind string
}

func collect[T interface{ GetLocation() *pb.StmtLocationInFile }](out []branch, kind string, nodes []T) []branch {
	for _, node := range nodes {
		out = append(out, branch{int(node.GetLocation().GetStartLine()), kind})
	}
	return out
}

func branches(fn *pb.StmtFunction) []branch {
	s := fn.GetStmts()
	out := []branch{{int(fn.GetLocation().GetStartLine()), "Function entry"}}
	if s == nil {
		return out
	}
	out = collect(out, "If", s.StmtDecisionIf)
	out = collect(out, "Else if", s.StmtDecisionElseIf)
	out = collect(out, "Loop", s.StmtLoop)
	out = collect(out, "Case", s.StmtDecisionCase)
	out = collect(out, "Catch", s.StmtDecisionCatch)
	out = collect(out, "Conditional expression", s.StmtDecisionTernary)
	out = collect(out, "Short-circuit operator", s.StmtDecisionLogical)
	slices.SortStableFunc(out, func(a, b branch) int { return cmp.Compare(a.Line, b.Line) })
	return out
}
