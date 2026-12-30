package conformance

import (
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

// Rattle extends the syntax of Rust, so every program written for Rust is read
// again as Rattle and has to score the same.
//
// The dependency scenarios are left out on purpose: the modules and the crates
// of Rattle are not resolved yet.
func init() {
	for _, table := range [][]scenario{scenarios, cognitiveScenarios} {
		for _, sc := range table {
			if src, ok := sc.impl[langRust]; ok {
				sc.impl[langRattle] = src
			}
		}
	}
	for _, sc := range llocScenarios {
		if src, ok := sc.impl[langRust]; ok {
			sc.impl[langRattle] = src
		}
	}
	documentedFixture[langRattle] = documentedFixture[langRust]
}

// What Rattle adds to Rust states or proves what the code does. None of it is
// a decision, an instruction or a parse error.
func TestRattleProofsAddNoComplexityNorLogicalLine(t *testing.T) {
	const body = "{\n\tif x > max && max > 0 {\n\t\treturn max;\n\t}\n\tx\n}\n"
	const signature = "pub fn f(x: usize, max: usize) -> usize\n"
	for name, src := range map[string]string{
		"bare":      signature + body,
		"contracts": signature + "\trequires { 0 < max }\n\tensures { (result ≡ x) ⊎ (result ≡ max) }\n" + body,
		"ghost use": "ghost { from Rattle.kernel.specs.Tests use bits, float };\n\n" + signature + body,
	} {
		t.Run(name, func(t *testing.T) {
			file, err := engine.CreateTestFileWithCode(runnerFor(langRattle), src)
			require.NoError(t, err)
			require.Empty(t, file.Errors)
			analyzer.AnalyzeFile(file)
			fn := findFunction(file.Stmts, "f", map[*pb.Stmts]bool{})
			require.NotNil(t, fn)
			require.EqualValues(t, 3, fn.Stmts.Analyze.Complexity.GetCyclomatic())
			require.EqualValues(t, 3, fn.LinesOfCode.GetLogicalLinesOfCode())
		})
	}
}
