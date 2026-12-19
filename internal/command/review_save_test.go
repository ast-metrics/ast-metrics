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
	"github.com/ast-metrics/ast-metrics/internal/review"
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
		"out.html": `data-severity="high"`, "out.md": "## AST Metrics", "out.json": `"decisionLine": 38`,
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
		if name == "out.html" {
			require.Contains(t, string(saved), "<code>HEAD</code>")
		}
	}

	page := findingsPage(&review.Result{Summary: review.Summary{High: 1, Low: 2}, Regressions: []review.Finding{
		{Severity: review.SeverityHigh, File: "a.go", Subject: "shop", Message: "shop now imports cart"},
		{Severity: review.SeverityLow, File: "b.go", Subject: "b.go", Message: "x"},
		{Severity: review.SeverityLow, File: "a.go", Subject: "A", Line: 3, Message: "8 -> 9"},
	}})
	require.Equal(t, 3, page.Total)
	require.Len(t, page.Files, 2)
	require.Equal(t, "a.go", page.Files[0].File)
	require.Empty(t, page.Files[0].Findings[0].Subject, "the message names it already")
	require.Equal(t, "8 → 9", page.Files[0].Findings[1].Message)
	require.Empty(t, page.Files[1].Findings[0].Subject)

	cmd := NewReviewCommand(config, &bytes.Buffer{}, nil)
	cmd.Output = "out.pdf"
	require.ErrorContains(t, cmd.Execute(), "cannot save the review")
}
