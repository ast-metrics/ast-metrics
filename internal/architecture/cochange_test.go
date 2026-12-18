package architecture

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHistorySample(t *testing.T) {
	var b strings.Builder
	files := map[string]bool{"a.go": true, "edited.go": true, "b\twith\nnewline.py": false, "rare.go": false}
	for i := 1; i <= 7; i++ {
		fmt.Fprintf(&b, "\x00%040d\x00\n", i)
		if i == 1 {
			continue
		} // whitespace-only commit
		b.WriteString("1\t1\ta.go\x001\t1\tedited.go\x00")
		if i <= 4 {
			b.WriteString("2\t0\tb\twith\nnewline.py\x00")
		}
		if i <= 3 {
			b.WriteString("1\t2\trare.go\x00")
		}
		if i == 7 {
			b.WriteString(strings.Repeat("1\t1\tother\x00", fileLimit))
		}
	}
	sample, err := readSample(strings.NewReader(b.String()), files)
	require.NoError(t, err)
	require.Equal(t, 7, sample.Scanned)
	require.Equal(t, 1, sample.Skipped)
	require.Equal(t, 2, sample.Matches)
	require.Equal(t, "a.go", sample.Groups[0].Source)
	c := sample.Groups[0].Candidates[0]
	require.Equal(t, "b\twith\nnewline.py", c.File)
	require.Equal(t, 60, c.Percent)
	require.Equal(t, 100, c.Reverse)
	require.Len(t, c.Evidence, 5)
}

func TestReviewHintsUseBaseAndExcludeChangedFiles(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	for i := 0; i <= 4; i++ {
		write(t, root, "pay.go", fmt.Sprintf("package shop\nconst Limit = %d\n", i))
		write(t, root, "pay_test.go", fmt.Sprintf("package shop\nconst Expected = %d\n", i))
		git("add", ".")
		git("commit", "-qm", "update limit")
	}
	git("tag", "baseline")
	write(t, root, "pay.go", "package shop\nconst Limit = 42\n")
	git("commit", "-qam", "change only payment")
	c, err := CheckForReport(root, "baseline")
	require.NoError(t, err)
	require.Equal(t, 4, c.Watch.Scanned)
	require.Equal(t, 1, c.Watch.Matches)
	require.False(t, c.Broke())
	var out bytes.Buffer
	require.NoError(t, c.WriteHTML(&out))
	require.Contains(t, out.String(), "Changed together in 4 of 4 commits")
	require.Contains(t, out.String(), "data:image/png;base64,")
	write(t, root, "pay_test.go", "package shop\nconst Expected = 42\n")
	git("add", "pay_test.go")
	c, err = CheckForReport(root, "baseline")
	require.NoError(t, err)
	require.Zero(t, c.Watch.Matches)
}

func TestReportComparesScoresIncludingUntracked(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	git("init", "-q")
	write(t, root, "price.go", "package shop\nfunc fee(n int) int {return n}\n")
	git("add", ".")
	git("commit", "-qm", "initial")
	write(t, root, "price.go", "package shop\nfunc fee(n int) int {if n<0{return 0};return n}\n")
	write(t, root, "new.go", "package shop\nfunc extra()int{return 5}\n")
	c, err := CheckForReport(root, "HEAD")
	require.NoError(t, err)
	require.Len(t, c.Scores.Rows, 2)
	require.Nil(t, c.Scores.Rows[0].Before)
	require.Equal(t, 0, c.Scores.Rows[1].Before.Cognitive)
	require.Equal(t, 1, c.Scores.Rows[1].After.Cognitive)
	var html bytes.Buffer
	require.NoError(t, c.WriteHTML(&html))
	require.Contains(t, html.String(), "price.go:2")
	require.Contains(t, html.String(), `data-old="0" data-old-cc="1" data-now="1" data-now-cc="2"`)
}
