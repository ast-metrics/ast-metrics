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

func TestReviewReportsBrokenOutput(t *testing.T) {
	for _, format := range []string{"text", "json", "markdown"} {
		t.Run(format, func(t *testing.T) {
			r, w := io.Pipe()
			require.NoError(t, r.Close())
			defer w.Close()
			cmd := ReviewCommand{Format: format, out: w}
			result := review.Compare(nil, nil, "", "", review.DefaultOptions())
			require.ErrorIs(t, cmd.finish(&result), io.ErrClosedPipe)
		})
	}
}
