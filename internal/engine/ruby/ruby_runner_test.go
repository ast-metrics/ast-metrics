package ruby

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParsesItBlockAsIdentifier(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f(xs)\n  xs.map { it * 2 }\nend\n")
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	assert.Equal(t, "Ruby", file.ProgrammingLanguage)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, "f", fn[0].Name.Short)
	analyzer.AnalyzeFile(file)
	assert.Equal(t, int32(1), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
}

func TestParsesPatternMatching(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f(a)\n  case a\n  in 1\n    1\n  in 2\n    2\n  else\n    0\n  end\nend\n")
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(3), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
}

func TestRubyTestFileSuffix(t *testing.T) {
	assert.True(t, isTestPath("widget_spec.rb"))
	assert.True(t, isTestPath("widget_test.rb"))
	assert.False(t, isTestPath("widget.rb"))
}

func TestModifierIfIsADecision(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  return 1 if a > 0\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(2), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
}

func TestOrWriteIsADecision(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  a ||= 1\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(2), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
	assert.Equal(t, int32(0), fn[0].GetCognitiveComplexity())
}

func TestSafeNavigationIsADecision(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  x&.to_s\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(2), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
	assert.Equal(t, int32(0), fn[0].GetCognitiveComplexity())
}

func TestSafeNavigationDoesNotInflateCognitiveRun(t *testing.T) {
	// `x&.foo && y` is one boolean run (cognitive 1), not two: the `&.` call is
	// not a logical operator, so operatorRuns must not read it as one.
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  x&.foo && y\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(3), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
	assert.Equal(t, int32(1), fn[0].GetCognitiveComplexity())
}

func TestDefineMethodBlockIsAFunction(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "class C\n  define_method(:dynamic) do\n    if x\n      1\n    end\n  end\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, "dynamic", fn[0].Name.Short)
	assert.Equal(t, int32(2), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
}

func TestDefineMethodLambdaArgIsAFunction(t *testing.T) {
	// A method can also be defined with a lambda-like second argument instead of
	// a trailing block; all four forms carry the method body and parameters.
	cases := map[string]string{
		"arrow":    "define_method(:dynamic, ->(arg) {\n    if arg\n      1\n    end\n  })",
		"lambda":   "define_method(:dynamic, lambda { |arg|\n    if arg\n      1\n    end\n  })",
		"proc":     "define_method(:dynamic, proc { |arg|\n    if arg\n      1\n    end\n  })",
		"Proc.new": "define_method(:dynamic, Proc.new { |arg|\n    if arg\n      1\n    end\n  })",
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "class C\n  "+call+"\nend\n")
			require.NoError(t, err)
			analyzer.AnalyzeFile(file)
			fn := engine.GetFunctionsInFile(file)
			require.Len(t, fn, 1)
			assert.Equal(t, "dynamic", fn[0].Name.Short)
			assert.Equal(t, int32(2), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
			require.Len(t, fn[0].Parameters, 1)
			assert.Equal(t, "arg", fn[0].Parameters[0].Name)
		})
	}
}

func TestAssignmentOperatorsReachHalstead(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f(a)\n  @a = 1\n  a += 1\nend\n")
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	ops := map[string]bool{}
	for _, op := range fn[0].Operators {
		ops[op.Name] = true
	}
	assert.True(t, ops["="], "assignment: %v", ops)
	assert.True(t, ops["+="], "operator write: %v", ops)
	assert.False(t, ops["+"], "+= must not be stored as +")
	assert.Greater(t, fn[0].Stmts.Analyze.Volume.GetHalsteadVolume(), float64(0))
}

func TestNestedClassIsCountedOnceInTheFile(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "class Outer\n  class Inner\n    def f\n      if a\n      end\n    end\n  end\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	require.Len(t, file.Stmts.StmtClass, 1)
	outer := file.Stmts.StmtClass[0]
	require.Len(t, outer.Stmts.StmtClass, 1)
	assert.Equal(t, outer.Stmts.Analyze.Complexity.GetCyclomatic(), file.Stmts.Analyze.Complexity.GetCyclomatic())
}

func TestNestedDefDoesNotInflateParentLLOC(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  def g\n    a = 1\n  end\nend\n")
	require.NoError(t, err)
	require.Len(t, file.Stmts.StmtFunction, 1)
	f := file.Stmts.StmtFunction[0]
	require.Len(t, f.Stmts.StmtFunction, 1)
	g := f.Stmts.StmtFunction[0]
	assert.Equal(t, int32(1), g.LinesOfCode.LogicalLinesOfCode)
	assert.GreaterOrEqual(t, f.LinesOfCode.LogicalLinesOfCode, g.LinesOfCode.LogicalLinesOfCode)
}

func TestCallChainDoesNotInflateLLOC(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  foo\n    .bar\n    .baz\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(1), fn[0].LinesOfCode.LogicalLinesOfCode)
}

func TestRequireDoesNotCountAsLLOC(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "require \"json\"\nrequire_relative \"./h\"\ndef f\n  1\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	assert.Equal(t, int32(1), file.LinesOfCode.LogicalLinesOfCode)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, int32(1), fn[0].LinesOfCode.LogicalLinesOfCode)
}

func TestBeginAtColumnZeroIsTheComment(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "=begin\ndoc\n=end\ndef f\n  x =begin\n    1\n  end\nend\n")
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	assert.Equal(t, int32(3), file.LinesOfCode.CommentLinesOfCode)
	assert.GreaterOrEqual(t, file.LinesOfCode.NonCommentLinesOfCode, int32(4))
	require.Len(t, file.Stmts.StmtFunction, 1)
}

func TestParseAcceptsAPathThatLooksLikeAFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "-widget.rb")
	require.NoError(t, os.WriteFile(path, []byte("def f\n  1\nend\n"), 0o644))
	file, err := (&RubyRunner{}).Parse(path)
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	require.Len(t, file.Stmts.StmtFunction, 1)
}

func TestNestedDefDoesNotInflateParent(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f; def g; if a; end; end; end\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	require.Len(t, file.Stmts.StmtFunction, 1)
	f := file.Stmts.StmtFunction[0]
	assert.Equal(t, "f", f.Name.Short)
	assert.Equal(t, int32(1), f.Stmts.Analyze.Complexity.GetCyclomatic())
	require.Len(t, f.Stmts.StmtFunction, 1)
	g := f.Stmts.StmtFunction[0]
	assert.Equal(t, "g", g.Name.Short)
	assert.Equal(t, int32(2), g.Stmts.Analyze.Complexity.GetCyclomatic())
}

func TestParameterDefaultTernaryIsADecision(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f(a = b > 0 ? 1 : 2); end\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.Equal(t, "f", fn[0].Name.Short)
	assert.Equal(t, int32(2), fn[0].Stmts.Analyze.Complexity.GetCyclomatic())
}

func TestBinaryStringLiteralStillParses(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f\n  \"\\x1F\\x8B\"\nend\n")
	require.NoError(t, err)
	require.NotNil(t, file.Stmts)
	require.Empty(t, file.Errors)
	assert.Equal(t, "Ruby", file.ProgrammingLanguage)
}

func TestSyntaxErrorReturnsFileWithErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.rb")
	require.NoError(t, os.WriteFile(path, []byte("def f("), 0o644))
	file, err := (&RubyRunner{}).Parse(path)
	require.NoError(t, err)
	require.NotNil(t, file)
	assert.Equal(t, "Ruby", file.ProgrammingLanguage)
	assert.NotEmpty(t, file.Errors)
}
