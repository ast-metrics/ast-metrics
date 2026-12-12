package analyzer

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/ruby"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A Ruby file is as complex as what it declares, however deep the modules
// around it: the rules, the hotspots and the reports read it from the file.
func TestARubyFileHoldsTheComplexityOfItsModules(t *testing.T) {
	body := "def x(a)\n  if a then 1 end\nend\n"
	for name, test := range map[string]struct {
		source  string
		methods int
		ccn     int32
	}{
		"class":                    {"class A\n" + body + "end\n", 1, 2},
		"class in a module":        {"module M\nclass A\n" + body + "end\nend\n", 1, 2},
		"class in nested modules":  {"module M\nmodule N\nclass A\n" + body + "end\nend\nend\n", 1, 2},
		"method in a module":       {"module M\n" + body + "end\n", 1, 2},
		"method in nested modules": {"module M\nmodule N\n" + body + "end\nend\n", 1, 2},
		"class in a class":         {"module M\nclass A\n" + body + "class B\n" + body + "end\nend\nend\n", 2, 4},
		"module in a class":        {"class A\n" + body + "module M\n" + body + "end\nend\n", 2, 4},
	} {
		t.Run(name, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(&ruby.RubyRunner{}, test.source)
			require.NoError(t, err)
			AnalyzeFile(file)
			require.NotNil(t, file.Stmts.Analyze.Complexity.Cyclomatic)
			assert.Equal(t, test.ccn, *file.Stmts.Analyze.Complexity.Cyclomatic)
			assert.Len(t, engine.GetFunctionsInFile(file), test.methods)
			assert.NotNil(t, file.Stmts.Analyze.Volume.HalsteadVolume)
		})
	}
}
