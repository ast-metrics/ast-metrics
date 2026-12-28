package complexity

import (
	"github.com/ast-metrics/ast-metrics/internal/engine/treesitter"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestDecisionScores(t *testing.T) {
	previous := treesitter.StructureOnly.Swap(true)
	defer treesitter.StructureOnly.Store(previous)
	for file, src := range map[string]string{
		"f.go":   "package s\nfunc fee(n int) int {if n>0 {if n<9{return n}};return 0}",
		"f.ts":   "export function fee(n:number){if(n>0){if(n<9)return n;}return 0;}",
		"f.tsx":  "export function fee(n:number){if(n>0){if(n<9)return n;}return 0;}",
		"f.py":   "def fee(n):\n if n>0:\n  if n<9:\n   return n\n return 0\n",
		"f.java": "class Price { int fee(int n){if(n>0){if(n<9)return n;}return 0;} }",
		"f.cs":   "class Price { int fee(int n){if(n>0){if(n<9)return n;}return 0;} }",
		"f.rb":   "def fee(n)\n if n>0\n if n<9\n return n\n end\n end\n 0\nend",
		"f.cpp":  "int fee(int n){if(n>0){if(n<9)return n;}return 0;}",
		"f.rs":   "fn fee(n:i32)->i32 { if n>0 { if n<9 {return n;} } 0 }",
		"f.php":  "<?php function fee($n){if($n>0){if($n<9)return $n;}return 0;}",
	} {
		t.Run(file, func(t *testing.T) {
			scores := measure(file, []byte(src))
			require.Len(t, scores, 1)
			for _, s := range scores {
				require.NotNil(t, s)
				require.Equal(t, 3, s.Cognitive)
				require.Equal(t, 3, s.Cyclomatic)
				require.Len(t, s.Steps, 2)
				require.Equal(t, int32(2), s.Steps[1].Points)
				require.Equal(t, s.Cyclomatic, len(s.Branches))
				require.Positive(t, s.Branches[1].Line)
			}
		})
	}
}

func TestAmbiguousAndInvalidScores(t *testing.T) {
	overload := measure("a.java", []byte("class A {void reset(int i) {} void reset() {} }"))
	var report Report
	report.compare("a.java", overload, functions{})
	require.Equal(t, 1, report.Ambiguous)
	report.compare("b.go", functions{"f": {Line: 1}}, measure("b.go", []byte("package s\nfunc f(")))
	require.Equal(t, []string{"b.go"}, report.Skipped)
	require.Empty(t, report.Rows)
}

func TestExplainMixedDecisions(t *testing.T) {
	src := []byte("package s\nfunc fee(n int) int {\n if n>5 && n<10 {\n  return fee(n-1)\n } else {return n}\n}")
	score := measure("price.go", src)["fee"]
	require.NotNil(t, score)
	var sum int
	for _, s := range score.Steps {
		sum += int(s.Points)
	}
	require.Equal(t, score.Cognitive, sum)
	require.Equal(t, score.Cyclomatic, len(score.Branches))
	require.Equal(t, []treesitter.CognitiveStep{
		{Line: 3, Kind: "If", Points: 1},
		{Line: 3, Kind: "Boolean sequence", Points: 1},
		{Line: 4, Kind: "Recursive call", Points: 1},
		{Line: 5, Kind: "Else", Points: 1},
	}, score.Steps)
}
