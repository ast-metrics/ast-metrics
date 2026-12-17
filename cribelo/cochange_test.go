package cribelo

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseCoChangeLog(t *testing.T) {
	out := "\x01200\n\nM\tpkg/a.go\nR087\tpkg/old.go\tpkg/new.go\n\x01100\n\nA\tpkg/a.go\nA\tpkg/old.go\nD\tgone.go\n"
	commits := parseCoChangeLog(out)
	require.Len(t, commits, 2)
	assert.Equal(t, int64(100), commits[0].time, "oldest first")
	assert.Equal(t, []coFile{{'A', "pkg/a.go", ""}, {'A', "pkg/old.go", ""}, {'D', "gone.go", ""}}, commits[0].files)
	assert.Equal(t, []coFile{{'M', "pkg/a.go", ""}, {'R', "pkg/new.go", "pkg/old.go"}}, commits[1].files)
}

func TestLineageFollowsRenames(t *testing.T) {
	l := newLineage()
	ids, existed := l.apply(coCommit{files: []coFile{{'A', "a.go", ""}, {'M', "b.go", ""}}})
	assert.Equal(t, []bool{false, true}, existed, "a modified file existed even before the log")
	renamed, _ := l.apply(coCommit{files: []coFile{{'R', "c.go", "b.go"}}})
	assert.Equal(t, ids[1], renamed[0], "a rename keeps the lineage")
	assert.Equal(t, "c.go", l.paths[ids[1]])
	_, known := l.ids["b.go"]
	assert.False(t, known)
	l.apply(coCommit{files: []coFile{{'D', "a.go", ""}}})
	assert.Equal(t, "", l.paths[ids[0]], "a deleted file has no path")
}

func TestCoIndexCountsAndExpires(t *testing.T) {
	x := newCoIndex()
	x.add(10, []int{1, 2})
	x.add(20, []int{1, 2, 2, 3})
	x.add(30, []int{1})
	bulk := make([]int, coChangeBulk+1)
	for i := range bulk {
		bulk[i] = 100 + i
	}
	bulk[0] = 1
	x.add(40, bulk)
	assert.Equal(t, 3, x.commits[1], "the bulk commit is left out")
	assert.Equal(t, 2, x.pairs[1][2])
	assert.Equal(t, 1, x.pairs[2][3])
	x.expire(15)
	assert.Equal(t, 2, x.commits[1])
	assert.Equal(t, 1, x.pairs[1][2])
	x.expire(100)
	assert.Empty(t, x.commits)
	assert.Empty(t, x.pairs[1])
}

func TestPartnersThresholdsAndOrder(t *testing.T) {
	x := newCoIndex()
	// 1 goes with 2 in 5 of 5 commits, with 3 in 4 of 5, with 4 in 1.
	for i := 0; i < 5; i++ {
		ids := []int{1, 2}
		if i < 4 {
			ids = append(ids, 3)
		}
		if i == 0 {
			ids = append(ids, 4)
		}
		x.add(int64(i), ids)
	}
	all := func(int) bool { return true }
	rules := x.partners([]int{1}, all, all, 2, 0.5)
	require.Len(t, rules, 2)
	assert.Equal(t, coRule{from: 1, to: 2, both: 5, seen: 5}, rules[0])
	assert.Equal(t, coRule{from: 1, to: 3, both: 4, seen: 5}, rules[1])

	assert.Len(t, x.partners([]int{1}, all, all, 2, 0.9), 1, "confidence 0.8 is under 0.9")
	assert.Empty(t, x.partners([]int{1, 2, 3}, func(id int) bool { return id == 1 }, all, 2, 0.5), "partners in the change are not stated")
	assert.Empty(t, x.partners([]int{1}, func(int) bool { return false }, all, 2, 0.5), "only sources state partners")
	assert.Len(t, x.partners([]int{1}, all, func(id int) bool { return id != 2 }, 2, 0.5), 1, "a deleted partner is not stated")

	// 2 and 3 both point at 1: the strongest rule is kept, once.
	rules = x.partners([]int{2, 3}, all, all, 2, 0.5)
	require.Len(t, rules, 1)
	assert.Equal(t, coRule{from: 2, to: 1, both: 5, seen: 5}, rules[0], "same confidence as 3 → 1, more support")
}

func TestReplayCoChangeLeaveOneOut(t *testing.T) {
	day := int64(24 * 3600)
	var log []coCommit
	// a.go and b.go always change together, ten times; c.go goes alone.
	for i := 0; i < 10; i++ {
		log = append(log, coCommit{time: int64(i) * day, files: []coFile{{'M', "a.go", ""}, {'M', "b.go", ""}}})
		log = append(log, coCommit{time: int64(i)*day + 1, files: []coFile{{'M', "c.go", ""}}})
	}
	// The last two commits are evaluated: one forgets b.go, one is whole.
	log = append(log, coCommit{time: 20 * day, files: []coFile{{'M', "a.go", ""}, {'M', "b.go", ""}}})
	log = append(log, coCommit{time: 21 * day, files: []coFile{{'M', "a.go", ""}}})
	bt := replayCoChange(log, 2, CoChangeBacktestOptions{Window: 90 * day, FollowUp: 7 * day, Supports: []int{5}, Confidences: []float64{0.9}, MaxFacts: []int{1}})
	require.Len(t, bt.Rows, 1)
	row := bt.Rows[0]
	assert.Equal(t, 2, bt.Commits)
	// Leaving b.go out of the first one, a.go brings it back; leaving
	// a.go out, b.go is a Go file too and brings a.go back.
	assert.Equal(t, 2, row.Queries)
	assert.Equal(t, 2, row.Predictions)
	assert.Equal(t, 2, row.Hits)
	assert.Equal(t, 1.0, row.Precision)
	// Whole, the first is complete and the second names b.go: one alarm.
	assert.Equal(t, 2, row.Intact)
	assert.Equal(t, 1, row.Alarmed)
	assert.Equal(t, 1, row.Facts)
}

func TestReplayCoChangeHasNoLeak(t *testing.T) {
	day := int64(24 * 3600)
	// The pair only ever appears from the evaluated commits on: no rule
	// can know it when the first of them is judged.
	var log []coCommit
	for i := 0; i < 6; i++ {
		log = append(log, coCommit{time: int64(i) * day, files: []coFile{{'M', "a.go", ""}, {'M', "b.go", ""}}})
	}
	bt := replayCoChange(log, 6, CoChangeBacktestOptions{Window: 90 * day, FollowUp: 7 * day, Supports: []int{5}, Confidences: []float64{0.9}, MaxFacts: []int{1}})
	row := bt.Rows[0]
	assert.Equal(t, 12, row.Queries)
	// Only the sixth commit has five before it.
	assert.Equal(t, 2, row.Hits)
	assert.Equal(t, 2, row.Predictions)
}

func TestCoChangeFactsOnARepository(t *testing.T) {
	dir := initRepo(t)
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	put(t, dir, "go.mod", "module example.com/co\n\ngo 1.21\n")
	put(t, dir, "pkg/a.go", "package pkg\n\nfunc A() int { return 0 }\n")
	put(t, dir, "pkg/old_b.go", "package pkg\n\nfunc B() int { return 0 }\n")
	put(t, dir, "pkg/c.go", "package pkg\n\nfunc C() int { return 0 }\n")
	date := base.Format(time.RFC3339)
	git(t, dir, date, "add", "-A")
	git(t, dir, date, "commit", "-q", "-m", "initial")
	// b is renamed halfway: its past follows it.
	for i := 1; i <= 6; i++ {
		date = base.AddDate(0, 0, i).Format(time.RFC3339)
		if i == 3 {
			git(t, dir, date, "mv", "pkg/old_b.go", "pkg/b.go")
		}
		b := "pkg/old_b.go"
		if i >= 3 {
			b = "pkg/b.go"
		}
		put(t, dir, "pkg/a.go", fmt.Sprintf("package pkg\n\nfunc A() int { return %d }\n", i))
		if i != 3 {
			put(t, dir, b, fmt.Sprintf("package pkg\n\nfunc B() int { return %d }\n", i))
		}
		git(t, dir, date, "add", "-A")
		git(t, dir, date, "commit", "-q", "-m", fmt.Sprintf("feat: step %d", i))
	}
	// A bulk commit touching a.go alone with many files would lower the
	// confidence if it counted.
	date = base.AddDate(0, 0, 7).Format(time.RFC3339)
	put(t, dir, "pkg/a.go", "package pkg\n\nfunc A() int { return 7 }\n")
	for i := 0; i < coChangeBulk; i++ {
		put(t, dir, fmt.Sprintf("gen/f%d.go", i), "package gen\n")
	}
	git(t, dir, date, "add", "-A")
	git(t, dir, date, "commit", "-q", "-m", "chore: vendor")
	git(t, dir, "", "branch", "base")

	// The change touches a.go and c.go, and leaves b.go alone.
	put(t, dir, "pkg/a.go", "package pkg\n\nfunc A() int { return 8 }\n")
	put(t, dir, "pkg/c.go", "package pkg\n\nfunc C() int { return 8 }\n")
	repo, err := OpenRepo(dir)
	require.NoError(t, err)
	sha, err := repo.ResolveRef("base")
	require.NoError(t, err)
	changes, err := repo.Changes(sha, "")
	require.NoError(t, err)
	now := base.AddDate(0, 0, 10).Unix()

	facts := coChangeFacts(repo, sha, changes, nil, now, DefaultCoChange)
	require.Len(t, facts, 1)
	assert.Equal(t, FactCoChange, facts[0].Kind)
	assert.Equal(t, "pkg/a.go", facts[0].Path)
	assert.Equal(t, []string{"pkg/b.go"}, facts[0].Files)
	assert.Equal(t, "`a.go` changed with `pkg/b.go` in 7 of its 7 commits of the last 90 days; this change leaves it alone", facts[0].Markdown())

	assert.Empty(t, coChangeFacts(repo, sha, changes, func(string) bool { return false }, now, DefaultCoChange), "a partner gone from the tree is not named")
	assert.Empty(t, coChangeFacts(repo, sha, changes, nil, base.AddDate(1, 0, 0).Unix(), DefaultCoChange), "out of the window")

	// Through Run: off by default, on with the option.
	plan, err := Run(repo, Options{Base: "base", Now: time.Unix(now, 0)})
	require.NoError(t, err)
	assert.Empty(t, FactsOf(plan.Facts, "pkg/a.go"))
	plan, err = Run(repo, Options{Base: "base", Now: time.Unix(now, 0), CoChange: true})
	require.NoError(t, err)
	var kinds []string
	for _, f := range plan.Facts {
		kinds = append(kinds, f.Kind)
	}
	assert.Contains(t, kinds, FactCoChange)
	again, err := Run(repo, Options{Base: "base", Now: time.Unix(now, 0), CoChange: true})
	require.NoError(t, err)
	assert.Equal(t, plan.Facts, again.Facts, "deterministic")
}
