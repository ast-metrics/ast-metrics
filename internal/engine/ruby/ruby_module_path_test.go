package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModuleQualifiedPath(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "module A::B\n  class C\n  end\nend\n")
	require.NoError(t, err)
	require.Len(t, file.Stmts.StmtNamespace, 1)
	ns := file.Stmts.StmtNamespace[0]
	assert.Equal(t, "B", ns.Name.Short)
	assert.Equal(t, "A::B", ns.Name.Qualified)
	require.Len(t, ns.Stmts.StmtClass, 1)
	assert.Equal(t, "A::B::C", ns.Stmts.StmtClass[0].Name.Qualified)
}

// A `module A::B` written inside another module or class must be qualified with
// the enclosing chain, the same way the classes and methods it declares are.
// Otherwise the module namespace disagrees with its own contents and the
// reparenting leaves it empty while its class stays in the outer scope.
func TestNestedQualifiedModuleKeepsEnclosingChain(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "module C\n  module A::B\n    class D\n    end\n  end\nend\n")
	require.NoError(t, err)
	require.Len(t, file.Stmts.StmtNamespace, 1)
	outer := file.Stmts.StmtNamespace[0]
	require.Equal(t, "C", outer.Name.Qualified)
	require.Len(t, outer.Stmts.StmtNamespace, 1)
	inner := outer.Stmts.StmtNamespace[0]
	assert.Equal(t, "C::A::B", inner.Name.Qualified)
	require.Len(t, inner.Stmts.StmtClass, 1)
	assert.Equal(t, "C::A::B::D", inner.Stmts.StmtClass[0].Name.Qualified)
}

func TestSingletonMethodQualified(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "class Foo\n  def self.bar; end\nend\n")
	require.NoError(t, err)
	fns := engine.GetFunctionsInFile(file)
	require.Len(t, fns, 1)
	assert.Equal(t, "bar", fns[0].Name.Short)
	assert.Equal(t, "Foo.bar", fns[0].Name.Qualified)
}

func TestRequirePercentQAndParens(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "require(%q{json})\nrequire_relative(%Q{./x})\n")
	require.NoError(t, err)
	specs := map[string]string{}
	for _, d := range file.Stmts.StmtExternalDependencies {
		specs[d.Namespace] = d.FunctionName
	}
	assert.Equal(t, "require", specs["json"])
	assert.Equal(t, "require_relative", specs["./x"])
}

func TestOneLinePatternCountsAsLLOC(t *testing.T) {
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, "def f(a)\n  a in Integer\n  a => Integer\nend\n")
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)
	fn := engine.GetFunctionsInFile(file)
	require.Len(t, fn, 1)
	assert.GreaterOrEqual(t, fn[0].LinesOfCode.LogicalLinesOfCode, int32(2))
}
