package command

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/ast-metrics/ast-metrics/internal/review"
	"github.com/stretchr/testify/require"
)

func TestReviewCreatesIndependentOutputDirectories(t *testing.T) {
	root := t.TempDir()
	cmd := ReviewCommand{
		out: io.Discard, Format: "json",
		ReportMarkdown: filepath.Join(root, "docs", "review.md"),
		ReportJson:     filepath.Join(root, "data", "review.json"),
		ReportSarif:    filepath.Join(root, "checks", "review.sarif"),
	}
	result := review.Compare(nil, nil, "", "", review.DefaultOptions())
	require.NoError(t, cmd.render(&result))
	for _, path := range []string{cmd.ReportMarkdown, cmd.ReportJson, cmd.ReportSarif} {
		require.FileExists(t, path)
	}
}
