package review

import (
	"strings"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/require"
)

func TestOldDebtNudgedIsNotAHighIssue(t *testing.T) {
	for _, c := range []struct {
		before, after int32
		want          Severity
	}{
		{72, 73, SeverityLow},    // the debt was there
		{24, 25, SeverityLow},    // one branch, whatever it crosses
		{72, 76, SeverityMedium}, // worse, not the doing of the change alone
		{22, 26, SeverityHigh},   // the change made it critical
		{12, 22, SeverityHigh},   // a clear jump
	} {
		base := []*pb.File{newFile("/base/a.go", "1", newFunction("A", c.before, 1))}
		head := []*pb.File{newFile("/head/a.go", "2", newFunction("A", c.after, 1))}
		got := Compare(head, base, "/head", "/base", DefaultOptions())
		require.Len(t, got.Regressions, 1)
		require.Equal(t, c.want, got.Regressions[0].Severity, "%d to %d", c.before, c.after)
	}
}

func TestWorstDamageComesFirstAndProductionBeforeTests(t *testing.T) {
	test := newFile("/head/a_test.go", "2", newFunction("T", 90, 1))
	test.IsTest = true
	head := []*pb.File{
		test,
		newFile("/head/b.go", "2", newFunction("B", 30, 1)),
		newFile("/head/c.go", "2", newFunction("C", 60, 1)),
	}
	got := Compare(head, nil, "/head", "/base", DefaultOptions())
	var files []string
	for _, f := range got.Regressions {
		files = append(files, f.File)
	}
	require.Equal(t, []string{"c.go", "b.go", "a_test.go"}, files)
}

func TestOneFileDoesNotHideTheOthers(t *testing.T) {
	head := []*pb.File{
		newFile("/head/big.go", "2", newFunction("A", 60, 1), newFunction("B", 50, 70), newFunction("C", 40, 130)),
		newFile("/head/small.go", "2", newFunction("D", 30, 1)),
	}
	got := Compare(head, nil, "/head", "/base", DefaultOptions())
	text := got.Text(3)
	require.Contains(t, text, "4 regressions to review, in 2 files")
	require.Contains(t, text, "big.go:1 · A")
	require.Contains(t, text, "  - [HIGH] line 70 · B")
	require.Contains(t, text, "  - 1 more in this file")
	require.Contains(t, text, "small.go:1 · D")
	require.Contains(t, text, "3 of 4 shown")
	require.Equal(t, 1, strings.Count(text, "big.go"))
}

func TestExplainPointsAtABranchTheChangeWrote(t *testing.T) {
	head := []*pb.File{newFile("/head/a.go", "2", newFunction("A", 30, 1))}
	written := Lines{"a.go": {{1, 6}}}
	got := CompareChange(head, nil, "/head", "/base", written, DefaultOptions())
	branches := []Decision{{Line: 3, Points: 2, Kind: "if"}, {Line: 5, Points: 4, Kind: "loop"}, {Line: 9, Points: 8, Kind: "if"}}
	got.Explain(written, func(string, string, int) []Decision { return branches })
	require.Equal(t, 5, got.Regressions[0].DecisionLine)
	require.Contains(t, got.Text(0), "→ Look at line 5 first (loop)")

	// Nothing to point at: nothing is said.
	got = CompareChange(head, nil, "/head", "/base", written, DefaultOptions())
	got.Explain(written, func(string, string, int) []Decision { return nil })
	require.NotContains(t, got.Text(0), "→")
}
