package ruby

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/stretchr/testify/assert"
)

func TestRubyInitializeDoesNotArtificiallyCreateCohesion(t *testing.T) {
	src := `
class Example
  def initialize
    @a = 1
    @b = 2
  end

  def use_a
    @a
  end

  def use_b
    @b
  end
end
`
	file, _ := engine.CreateTestFileWithCode(&RubyRunner{}, src)
	analyzer.AnalyzeFile(file)

	var measured *int32
	for _, class := range file.Stmts.StmtClass {
		if len(class.Stmts.StmtFunction) == 0 {
			continue
		}
		for _, method := range class.Stmts.StmtFunction {
			for _, operand := range method.Operands {
				assert.NotContains(t, operand.Name, "@")
			}
		}
		measured = class.Stmts.Analyze.ClassCohesion.Lcom4
	}

	assert.NotNil(t, measured)
	assert.Equal(t, int32(2), *measured)
}
