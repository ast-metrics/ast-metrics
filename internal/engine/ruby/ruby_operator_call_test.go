package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Explicit operator calls (`a.==(b)`, `a.<=>(b)`, ...) are operator methods,
// not cohesion signals: ExtractMethodCalls must leave them out the same way it
// leaves out `a + b`. They used to slip through because operatorName treated
// "=", "!" and "?" as name characters, so any operator built only from those
// ("==", "!=", "<=>", "===", "=~", "!~") read as a named call.
func TestOperatorMethodCallsAreNotNamedCalls(t *testing.T) {
	src := "def f(a, b)\n" +
		"  a.==(b)\n" +
		"  a.!=(b)\n" +
		"  a.<=(b)\n" +
		"  a.>=(b)\n" +
		"  a.<=>(b)\n" +
		"  a.===(b)\n" +
		"  a.=~(b)\n" +
		"  a.!~(b)\n" +
		"  a.<(b)\n" +
		"  a.[](b)\n" +
		"  a.+(b)\n" +
		"  a.foo(b)\n" +
		"end\n"
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, src)
	require.NoError(t, err)
	require.Empty(t, file.Errors)
	analyzer.AnalyzeFile(file)

	fns := engine.GetFunctionsInFile(file)
	require.Len(t, fns, 1)
	var calls []string
	for _, c := range fns[0].MethodCalls {
		calls = append(calls, c.Name)
	}
	assert.Equal(t, []string{"foo"}, calls, "only the named call must remain: %v", calls)
}

// A setter call (`self.b = v`) and a bang/question method keep their name:
// they carry a letter, so they are named calls, not operators.
func TestNamedAndSetterCallsRemain(t *testing.T) {
	src := "class C\n" +
		"  def set_b(v)\n" +
		"    self.b = v\n" +
		"  end\n" +
		"  def check\n" +
		"    valid?\n" +
		"    save!\n" +
		"  end\n" +
		"end\n"
	file, err := engine.CreateTestFileWithCode(&RubyRunner{}, src)
	require.NoError(t, err)
	analyzer.AnalyzeFile(file)

	calls := map[string]bool{}
	for _, c := range engine.GetClassesInFile(file) {
		for _, f := range c.Stmts.StmtFunction {
			for _, mc := range f.MethodCalls {
				calls[mc.Name] = true
			}
		}
	}
	assert.True(t, calls["b"], "setter call: %v", calls)
	assert.True(t, calls["valid?"], "bang/question call: %v", calls)
	assert.True(t, calls["save!"], "bang/question call: %v", calls)
}
