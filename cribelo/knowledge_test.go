package cribelo

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseBlameAuthors(t *testing.T) {
	sha := strings.Repeat("a", 40)
	other := strings.Repeat("b", 40)
	out := sha + " 1 1 2\nauthor Old\nauthor-mail <Old@Example.com>\ncommitter-time 100\n\tx := 1\n" +
		sha + " 2 2\n\t// a comment\n" +
		other + " 3 3 1\nauthor-mail <new@example.com>\ncommitter-time 200\n\treturn x\n"
	lines := parseBlameAuthors(out)
	assert.Equal(t, []blamedLine{{100, "old@example.com"}, {200, "new@example.com"}}, lines, "comments left out, emails lowered")
}

func TestKnowledgeText(t *testing.T) {
	year := int64(365 * 24 * 3600)
	now := 10 * year
	old := []blamedLine{{now - 3*year, "a@x"}, {now - 2*year, "b@x"}, {now - 2*year - 5, "a@x"}}

	text, ok := knowledgeText(old, map[string]bool{}, now)
	require.True(t, ok)
	assert.Equal(t, "the 3 lines this change rewrites had not changed for 2 years, and none of their 2 authors has committed in the past year", text)

	_, ok = knowledgeText(old, map[string]bool{"b@x": true}, now)
	assert.False(t, ok, "an author still commits")
	_, ok = knowledgeText(append(old, blamedLine{now - 10, "a@x"}), map[string]bool{}, now)
	assert.False(t, ok, "one line changed lately")
	_, ok = knowledgeText(old[:2], map[string]bool{}, now)
	assert.False(t, ok, "too few lines")
	text, ok = knowledgeText([]blamedLine{{now - year, "a@x"}, {now - year, "a@x"}, {now - year, "a@x"}}, map[string]bool{}, now)
	require.True(t, ok)
	assert.Contains(t, text, "for 1 year, and their author has not committed")
}

func TestKnowledgeFactsOnARepository(t *testing.T) {
	dir := initRepo(t)
	put(t, dir, "go.mod", "module example.com/kn\n\ngo 1.21\n")
	put(t, dir, "pkg/old.go", "package pkg\n\nfunc Old(x int) int {\n\tif x > 1 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n")
	put(t, dir, "pkg/live.go", "package pkg\n\nfunc Live(x int) int {\n\tif x > 1 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n")
	git(t, dir, "2020-03-01T10:00:00Z", "add", "-A")
	git(t, dir, "2020-03-01T10:00:00Z", "commit", "-q", "-m", "initial", "--author=Gone <gone@example.com>")
	put(t, dir, "pkg/kept.go", "package pkg\n\nfunc Kept(x int) int {\n\tif x > 1 {\n\t\treturn x * 2\n\t}\n\treturn x + 1\n}\n")
	git(t, dir, "2020-04-01T10:00:00Z", "add", "-A")
	git(t, dir, "2020-04-01T10:00:00Z", "commit", "-q", "-m", "kept", "--author=Here <here@example.com>")
	// Someone else keeps live.go going.
	put(t, dir, "pkg/live.go", "package pkg\n\nfunc Live(x int) int {\n\tif x > 2 {\n\t\treturn x * 3\n\t}\n\treturn x - 1\n}\n")
	git(t, dir, "2026-05-01T10:00:00Z", "add", "-A")
	git(t, dir, "2026-05-01T10:00:00Z", "commit", "-q", "-m", "tune", "--author=Here <here@example.com>")
	git(t, dir, "", "branch", "base")

	put(t, dir, "pkg/old.go", "package pkg\n\nfunc Old(x int) int {\n\tif x > 5 {\n\t\treturn x * 4\n\t}\n\treturn x + 7\n}\n")
	put(t, dir, "pkg/kept.go", "package pkg\n\nfunc Kept(x int) int {\n\tif x > 5 {\n\t\treturn x * 4\n\t}\n\treturn x + 7\n}\n")
	put(t, dir, "pkg/live.go", "package pkg\n\nfunc Live(x int) int {\n\tif x > 9 {\n\t\treturn x * 9\n\t}\n\treturn x - 9\n}\n")
	repo, err := OpenRepo(dir)
	require.NoError(t, err)
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	plan, err := Run(repo, Options{Base: "base", Now: now, Top: 3})
	require.NoError(t, err)
	assert.Empty(t, kindsOf(plan.Facts, FactKnowledge), "off by default")

	plan, err = Run(repo, Options{Base: "base", Now: now, Top: 3, Knowledge: true})
	require.NoError(t, err)
	require.Len(t, plan.Files, 3)
	for _, f := range plan.Files {
		assert.True(t, f.Read, f.Path)
	}
	facts := kindsOf(plan.Facts, FactKnowledge)
	require.Len(t, facts, 1, "live.go changed lately; the author of kept.go still commits")
	assert.Equal(t, "pkg/old.go", facts[0].Path)
	assert.Equal(t, "the 3 lines this change rewrites had not changed for 6 years, and their author has not committed in the past year", facts[0].Text)
	assert.NotContains(t, facts[0].Text, "Gone")

	again, err := Run(repo, Options{Base: "base", Now: now, Top: 3, Knowledge: true})
	require.NoError(t, err)
	assert.Equal(t, plan.Facts, again.Facts, "deterministic")
}

func kindsOf(facts []Fact, kind string) []Fact {
	var out []Fact
	for _, f := range facts {
		if f.Kind == kind {
			out = append(out, f)
		}
	}
	return out
}
