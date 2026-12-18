package typescript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/analyzer"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/stretchr/testify/require"
)

func TestGrammarFollowsFileExtension(t *testing.T) {
	for ext, expr := range map[string]string{"ts": "<string>value", "tsx": "<span>{value}</span>"} {
		t.Run(ext, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "render."+ext)
			src := "function render(value: string) { if (value) return " + expr + "; return null; }"
			require.NoError(t, os.WriteFile(path, []byte(src), 0600))
			file, err := (TypeScriptRunner{}).Parse(path)
			require.NoError(t, err)
			require.Empty(t, file.Errors)
			analyzer.AnalyzeFile(file)
			functions := engine.GetFunctionsInFile(file)
			require.Len(t, functions, 1)
			require.Equal(t, int32(2), functions[0].Stmts.Analyze.Complexity.GetCyclomatic())
		})
	}
}
