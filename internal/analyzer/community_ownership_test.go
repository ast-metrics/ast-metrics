package analyzer

import (
	"fmt"
	"strings"
	"testing"

	pb "github.com/ast-metrics/ast-metrics/pb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// commitBy gives the same commit, made by author, to every file named.
func commitBy(files map[string]*pb.File, hash, author string, names ...string) {
	for _, name := range names {
		file := files[name]
		if file.Commits == nil {
			file.Commits = &pb.Commits{}
		}
		file.Commits.Count++
		file.Commits.Commits = append(file.Commits.Commits, &pb.Commit{Hash: hash, Author: author})
	}
}

func TestACommunityChangedByTwoGroupsThatNeverMeetIsSplit(t *testing.T) {
	files := historyProject(t)
	// Alice and Bob share Leaf1; Carol keeps to Leaf10 and Leaf11. A
	// passer-by touches Leaf20 once, a bot touches everything.
	for i := 0; i < 5; i++ {
		commitBy(files, fmt.Sprintf("a%d", i), "Alice", `App\Wide\Leaf1`, `App\Wide\Leaf2`)
		commitBy(files, fmt.Sprintf("b%d", i), "Bob", `App\Wide\Leaf1`)
		commitBy(files, fmt.Sprintf("c%d", i), "Carol", `App\Wide\Leaf10`, `App\Wide\Leaf11`)
	}
	commitBy(files, "p", "Dan", `App\Wide\Leaf20`)
	commitBy(files, "bot", "dependabot[bot]", `App\Wide\Leaf2`, `App\Wide\Leaf10`)
	cm := historyCommunitiesOf(t, files)

	wide := communityNamed(cm, "Wide")
	require.NotNil(t, wide)
	assert.Equal(t, []OwnerGroup{{People: 2, Commits: 10, Files: 2}, {People: 1, Commits: 5, Files: 2}}, wide.OwnerGroups)

	split := findingsOfKind(cm, "ownership-split")
	require.Len(t, split, 1)
	assert.Equal(t, []string{wide.ID}, split[0].Communities)
	assert.Contains(t, split[0].Title, "2 groups who never touch the same files")
	assert.Contains(t, split[0].Detail, "10 from 2 people working on 2 files and 5 from one person working on 2 other files")
	for _, name := range []string{"Alice", "Bob", "Carol", "Dan", "dependabot"} {
		assert.NotContains(t, split[0].Title+split[0].Detail, name, "a finding never names a person")
	}
	assert.Contains(t, wide.Issues, "ownership-split")

	export := ExportCommunities(cm, false)
	for _, c := range export.Communities {
		if c.ID == wide.ID {
			assert.Equal(t, []OwnerGroupExport{{People: 2, Commits: 10, Files: 2}, {People: 1, Commits: 5, Files: 2}}, c.OwnerGroups)
		}
	}
}

func TestOneSharedFileMakesOneGroup(t *testing.T) {
	files := historyProject(t)
	for i := 0; i < 5; i++ {
		commitBy(files, fmt.Sprintf("a%d", i), "Alice", `App\Wide\Leaf1`)
		commitBy(files, fmt.Sprintf("c%d", i), "Carol", `App\Wide\Leaf10`)
	}
	commitBy(files, "meet", "Carol", `App\Wide\Leaf1`)
	cm := historyCommunitiesOf(t, files)

	wide := communityNamed(cm, "Wide")
	require.NotNil(t, wide)
	assert.Len(t, wide.OwnerGroups, 1)
	assert.Empty(t, findingsOfKind(cm, "ownership-split"))
}

func TestAFewCommitsSayNothingOfTheGroups(t *testing.T) {
	files := historyProject(t)
	for i := 0; i < 4; i++ {
		commitBy(files, fmt.Sprintf("a%d", i), "Alice", `App\Wide\Leaf1`)
		commitBy(files, fmt.Sprintf("c%d", i), "Carol", `App\Wide\Leaf10`)
	}
	cm := historyCommunitiesOf(t, files)
	assert.Nil(t, communityNamed(cm, "Wide").OwnerGroups, "8 commits are too few")
	assert.Empty(t, findingsOfKind(cm, "ownership-split"))
}

// scatteredMetrics lays out five communities and the commits of the year:
// the work of each author given as commits per community.
func scatteredMetrics(work map[string]map[string]int) (*CommunityMetrics, map[string]*historyCommit) {
	cm := &CommunityMetrics{HistoryAvailable: true}
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		cm.Communities = append(cm.Communities, &Community{ID: id, ShortName: "M" + id, Size: 5})
	}
	commits := map[string]*historyCommit{}
	for author, perCommunity := range work {
		for id, n := range perCommunity {
			for i := 0; i < n; i++ {
				commits[fmt.Sprintf("%s-%s-%d", author, id, i)] = &historyCommit{author: author, files: map[string]string{"f" + id: id}}
			}
		}
	}
	return cm, commits
}

func TestWorkSpreadOverManyCommunitiesStandsOutAgainstContributorsWithAHome(t *testing.T) {
	cm, commits := scatteredMetrics(map[string]map[string]int{
		"Ann": {"1": 7, "2": 6, "3": 6, "4": 5},
		"Ben": {"1": 30, "2": 2},
		"Cid": {"3": 25},
		"Dee": {"5": 2}, // not regular
	})
	ownershipOf(commits, cm)
	require.Len(t, cm.ScatteredWork, 1)
	assert.Equal(t, []string{"1", "2", "3", "4"}, cm.ScatteredWork[0].Communities)
	assert.Equal(t, 24, cm.ScatteredWork[0].Commits)
	assert.InDelta(t, 7.0/24, cm.ScatteredWork[0].TopShare, 1e-9)

	findings := ownershipFindingsOf(cm)
	require.Len(t, findings, 1)
	assert.Equal(t, "ownership-scattered", findings[0].Kind)
	assert.Equal(t, "One stream of work spans 4 communities", findings[0].Title)
	assert.True(t, strings.HasPrefix(findings[0].Detail, "24 commits of one regular contributor spread over M1, M2, M3 and M4, none taking more than 29%"), findings[0].Detail)
	assert.NotContains(t, findings[0].Detail, "Ann")
}

func TestScatteredWorkIsNothingWhenNobodyHasAHome(t *testing.T) {
	// A small team where everyone works everywhere.
	cm, commits := scatteredMetrics(map[string]map[string]int{
		"Ann": {"1": 7, "2": 6, "3": 6, "4": 5},
		"Ben": {"1": 30, "2": 2},
		"Cid": {"2": 6, "3": 6, "4": 6, "5": 6},
	})
	ownershipOf(commits, cm)
	assert.Empty(t, cm.ScatteredWork)
	assert.Empty(t, ownershipFindingsOf(cm))
}

func TestScatteredWorkIsNothingWhenItIsTheRule(t *testing.T) {
	// Two contributors keep to one community, three spread over all: the
	// spread is how this project works, not an exception.
	spread := map[string]int{"1": 6, "2": 6, "3": 6, "4": 6}
	cm, commits := scatteredMetrics(map[string]map[string]int{
		"Ann": spread, "Eve": spread, "Fay": spread,
		"Ben": {"1": 30},
		"Cid": {"3": 25},
	})
	ownershipOf(commits, cm)
	assert.Empty(t, cm.ScatteredWork)
}
