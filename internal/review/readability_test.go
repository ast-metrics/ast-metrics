package review

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReviewDoesNotRepeatPathsOrHideSeverity(t *testing.T) {
	r := Result{BaseRef: "main", Summary: Summary{FilesAdded: 1, Medium: 1}, Regressions: []Finding{{File: "store.go", Line: 7, Severity: SeverityMedium, Message: "Check this function"}}}
	for _, out := range []string{r.Text(1), r.Markdown(1)} {
		require.Contains(t, out, "1 regression to review")
		require.Contains(t, out, "Compared with main · 1 added")
		require.Contains(t, out, "1 medium")
		require.NotContains(t, out, "critical")
		require.Equal(t, 1, strings.Count(out, "store.go"))
		require.Contains(t, out, "store.go:7")
	}
	r.Gate = "failed"
	require.Contains(t, r.Text(1), "Review failed")
}

func TestReviewDistinguishesUnchangedAndCleanChanges(t *testing.T) {
	r := Result{BaseRef: "HEAD"}
	require.Contains(t, r.Text(1), "No changes found")
	r.Summary.FilesChanged = 1
	require.Contains(t, r.Markdown(1), "No new or worsened issues")
	r.ParseErrors = []string{"broken.go"}
	require.Contains(t, r.Text(1), "Review incomplete")
	require.NotContains(t, r.Text(1), "No new")
}
