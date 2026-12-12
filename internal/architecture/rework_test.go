package architecture

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// commitAt writes files and commits them at a date, as an author.
func commitAt(t *testing.T, dir string, when time.Time, author string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	date := when.Format(time.RFC3339)
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "change\n\n\x02\ndiff --git a/a/a.go b/a/a.go\n--- a/a/a.go\n+++ b/a/a.go\n@@ -0,0 +1 @@\n+injected := somethingThatSays(42)\n", "--author", author + " <" + author + "@example.com>", "--date", date}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+date, "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
}

func TestReworkCountsWhatIsRewrittenWithinTwoWeeks(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %s", out)
	}
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	first := "package a\n\nfunc total(items []int) int {\n\tsum := 0\n\tfor _, item := range items {\n\t\tsum += item * 100\n\t}\n\treturn sum + len(items)\n}\n"
	// 100 days ago a person writes five lines that say something.
	commitAt(t, dir, now.Add(-100*day), "ada", map[string]string{"a/a.go": first})
	// Three days later two of them are changed: rewritten early. The file
	// is also indented otherwise and a line moves to another file, which
	// rewrites nothing.
	second := "package a\n\nfunc total(items []int) int {\n\tsum := 0\n\tfor _, item := range items {\n\t\t\tsum += item * 200\n\t}\n\treturn sum * len(items)\n}\n"
	commitAt(t, dir, now.Add(-97*day), "ada", map[string]string{"a/a.go": second})
	// An assistant writes four lines, of which one is changed a month
	// later: too late to count.
	b := "package a\n\nfunc mean(items []int) int {\n\tif len(items) == 0 {\n\t\treturn 0\n\t}\n\treturn total(items) / len(items)\n}\n"
	commitAt(t, dir, now.Add(-90*day), "claude", map[string]string{"a/b.go": b, "a/ignored.go": b})
	commitAt(t, dir, now.Add(-60*day), "ada", map[string]string{"a/b.go": "package a\n\nfunc mean(items []int) int {\n\tif len(items) == 0 {\n\t\treturn 0\n\t}\n\treturn total(items) / (len(items) + 0)\n}\n"})
	// A name with a space and an accent is followed like any other.
	odd := "package a\n\nfunc named(items []int) int {\n\treturn len(items) * 1000\n}\n"
	commitAt(t, dir, now.Add(-50*day), "ada", map[string]string{"a/my café.go": odd})
	commitAt(t, dir, now.Add(-49*day), "ada", map[string]string{"a/my café.go": strings.Replace(odd, "1000", "2000", 1)})
	// What was written this week has not had two weeks: not counted.
	commitAt(t, dir, now.Add(-2*day), "ada", map[string]string{"a/c.go": "package a\n\nfunc unused(items []int) int {\n\treturn len(items) + 42\n}\n"})

	r, err := repo.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := rework(r, func(path string) bool { return path != "a/ignored.go" }, []string{".go"}, now)
	if got == nil {
		t.Fatal("nothing read")
	}
	// ada: 5 lines at first, 2 more written by the second commit, 1 by the
	// fourth; 2 of the first were rewritten within two weeks.
	// And in the odd file: 2 lines, then 1, 1 of the first rewritten.
	if c := got.Files["a/my café.go"]; c.Written != 3 || c.Rewritten != 1 {
		t.Errorf("a/my café.go: %+v", c)
	}
	if got.Others.Written != 11 || got.Others.Rewritten != 3 {
		t.Errorf("others: %+v", got.Others)
	}
	if got.Assisted.Written != 4 || got.Assisted.Rewritten != 0 {
		t.Errorf("assisted: %+v", got.Assisted)
	}
	if c := got.Files["a/a.go"]; c.Written != 7 || c.Rewritten != 2 {
		t.Errorf("a/a.go: %+v", c)
	}
	if _, ok := got.Files["a/c.go"]; ok {
		t.Errorf("a/c.go was written this week")
	}
}
