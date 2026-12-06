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
