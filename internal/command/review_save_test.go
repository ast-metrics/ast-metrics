package command

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/configuration"
	"github.com/ast-metrics/ast-metrics/internal/engine"
	"github.com/ast-metrics/ast-metrics/internal/engine/golang"
	"github.com/stretchr/testify/require"
)

func TestReviewNamesTheBranchAndSavesByExtension(t *testing.T) {
	dir := t.TempDir()
	inRepository(t, dir, "init", "-q", "-b", "main")
	writeIn(t, dir, "src/a.go", "package src\n\nfunc A(n int) int { return n }\n")
	inRepository(t, dir, "add", "-A")
	inRepository(t, dir, "commit", "-qm", "first")
	writeIn(t, dir, "src/a.go", "package src\n\nfunc A(n int) int {\n"+strings.Repeat("\tif n > 1 {\n\t\tn++\n\t}\n", 11)+
		"\tfor n > 2 {\n\t\tif n > 3 {\n\t\t\tn--\n\t\t}\n\t}\n\treturn n\n}\n")

	config := configuration.NewConfiguration()
	require.NoError(t, config.SetSourcesToAnalyzePath([]string{filepath.Join(dir, "src")}))
	for name, want := range map[string]string{
		"out.html": "<code>HEAD</code>", "out.md": "## AST Metrics", "out.json": `"decisionLine": 38`,
		"out.sarif": "sarif", "out.txt": "Look at line 38 first (if)",
	} {
		var out bytes.Buffer
		cmd := NewReviewCommand(config, &out, []engine.Engine{&golang.GolangRunner{}})
		cmd.BaseRef, cmd.Output = "HEAD", filepath.Join(t.TempDir(), name)
		require.NoError(t, cmd.Execute(), name)
		saved, err := os.ReadFile(cmd.Output)
		require.NoError(t, err)
		require.Contains(t, string(saved), want, name)
		require.Contains(t, out.String(), "Saved "+cmd.Output)
	}

	cmd := NewReviewCommand(config, &bytes.Buffer{}, nil)
	cmd.Output = "out.pdf"
	require.ErrorContains(t, cmd.Execute(), "cannot save the review")
}
