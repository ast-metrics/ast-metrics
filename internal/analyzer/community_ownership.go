package analyzer

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Conway's law, read backwards: the communities are the modules the
// dependencies draw, the authors of the commits are the people the work is
// split between, and where the two disagree the code is about to drift. Two
// readings:
//
//   - a community changed by groups of people who never touch the same file
//     is two modules held together by the dependencies, or one module whose
//     knowledge is split in two;
//   - work that spreads over many communities with none dominant, while the
//     other regular contributors each keep to one, follows other boundaries
//     than the ones the dependencies draw.
//
// Both read the commits the history reads (the last year, bulk changes left
// out), and say what they find of the code: the findings count people, they
// never name them.

// OwnerGroup is a group of people working on a community: the ones a file
// they both changed links, directly or through others. Two groups never
// changed the same file of the community.
type OwnerGroup struct {
	People  int
	Commits int
	Files   int
}

// ScatteredWork is the work of one regular contributor spreading over many
// communities, none dominant. Communities lists them, the most worked on
// first; TopShare is the share of the commits the first one takes.
type ScatteredWork struct {
	Communities []string
	Commits     int
	TopShare    float64
}

// Thresholds of the ownership analysis.
const (
	// A community says something of who works on it from this many commits.
	ownershipMinCommits = 10
	// A group counts once it made this many commits on the community and
	// this share of them, on this many files: below, it is a passer-by, or
	// the keeper of one file rather than of a part of the community (on
	// drupal-core, one person and three commits on one file of a 96-class
	// community was the only group that counted without the file floor).
	ownershipMinGroupCommits = 3
	ownershipMinGroupShare   = 0.2
	ownershipMinGroupFiles   = 2
	// A contributor is regular from this many commits of the year on the
	// placed communities, the shared kernel left out.
	ownershipRegularCommits = 20
	// A contributor has a home when one community takes this share of their
	// commits; their work is scattered when it reaches this many communities
	// (two commits at least on each) and none takes ownershipScatteredShare.
	ownershipHomeShare        = 0.5
	ownershipScatteredReach   = 4
	ownershipScatteredShare   = 0.35
	ownershipScatteredMinEach = 2
	// Scattered work only stands out against contributors keeping to a
	// community: at least this many of the regular ones, and most of them,
	// must have a home. In a small team where everyone works everywhere,
	// nobody does; in a framework run by maintainers, the scattered work is
	// the rule (on laravel/framework, 7 of 11 regular contributors, 2 with a
	// home), and saying so of each of them would be noise.
	ownershipMinHomed = 2
	// At most this many communities named in a finding.
	maxScatteredNamed = 4
)

// isBotAuthor tells the automated authors (dependabot, renovate, github
// actions), whose commits say nothing of how people split the work.
func isBotAuthor(author string) bool {
	return strings.HasSuffix(strings.ToLower(author), "[bot]")
}

// ownershipOf groups the authors of each community by the files they share,
// and finds the regular contributors whose work spreads over many
// communities.
func ownershipOf(commits map[string]*historyCommit, cm *CommunityMetrics) {
	if cm == nil || len(commits) == 0 {
		return
	}
	byID := map[string]*Community{}
	for _, c := range cm.Communities {
		byID[c.ID] = c
	}

	// Per community: the files each author changed and their commits there.
	// Per author: their commits on each community.
	files := map[string]map[string]map[string]bool{} // community -> author -> files
	perCommunity := map[string]map[string]int{}      // community -> author -> commits
	perAuthor := map[string]map[string]int{}         // author -> community -> commits
	totalOf := map[string]int{}                      // author -> commits on any community
	for _, hash := range slices.Sorted(maps.Keys(commits)) {
		c := commits[hash]
		if c.author == "" || isBotAuthor(c.author) {
			continue
		}
		touched := map[string]bool{}
		for path, id := range c.files {
			if id == SharedID {
				continue
			}
			if files[id] == nil {
				files[id] = map[string]map[string]bool{}
				perCommunity[id] = map[string]int{}
			}
			if files[id][c.author] == nil {
				files[id][c.author] = map[string]bool{}
			}
			files[id][c.author][path] = true
			touched[id] = true
		}
		if len(touched) == 0 {
			continue
		}
		if perAuthor[c.author] == nil {
			perAuthor[c.author] = map[string]int{}
		}
		totalOf[c.author]++
		for id := range touched {
			perCommunity[id][c.author]++
			perAuthor[c.author][id]++
		}
	}

	for id, byAuthor := range files {
		c := byID[id]
		if c == nil {
			continue
		}
		c.OwnerGroups = ownerGroupsOf(byAuthor, perCommunity[id])
	}
	cm.ScatteredWork = scatteredWorkOf(perAuthor, totalOf)
}

// ownerGroupsOf splits the authors of a community into the groups the files
// they share link, and keeps the ones weighing enough, the busiest first.
func ownerGroupsOf(files map[string]map[string]bool, commits map[string]int) []OwnerGroup {
	total := 0
	for _, n := range commits {
		total += n
	}
	if total < ownershipMinCommits {
		return nil
	}
	authors := slices.Sorted(maps.Keys(files))
	parent := map[string]string{}
	var find func(string) string
	find = func(a string) string {
		if parent[a] == a {
			return a
		}
		parent[a] = find(parent[a])
		return parent[a]
	}
	for _, a := range authors {
		parent[a] = a
	}
	firstAuthorOf := map[string]string{}
	for _, a := range authors {
		for _, path := range slices.Sorted(maps.Keys(files[a])) {
			if other, ok := firstAuthorOf[path]; ok {
				ra, ro := find(a), find(other)
				if ra != ro {
					// the smaller name is the root: the groups do not depend
					// on the order of the work
					if ra < ro {
						parent[ro] = ra
					} else {
						parent[ra] = ro
					}
				}
				continue
			}
			firstAuthorOf[path] = a
		}
	}
	type group struct {
		root string
		OwnerGroup
	}
	groups := map[string]*group{}
	groupFiles := map[string]map[string]bool{}
	for _, a := range authors {
		root := find(a)
		g := groups[root]
		if g == nil {
			g = &group{root: root}
			groups[root] = g
			groupFiles[root] = map[string]bool{}
		}
		g.People++
		g.Commits += commits[a]
		for path := range files[a] {
			groupFiles[root][path] = true
		}
	}
	kept := []*group{}
	for root, g := range groups {
		g.Files = len(groupFiles[root])
		if g.Commits >= ownershipMinGroupCommits && float64(g.Commits) >= ownershipMinGroupShare*float64(total) && g.Files >= ownershipMinGroupFiles {
			kept = append(kept, g)
		}
	}
	slices.SortFunc(kept, func(x, y *group) int {
		if x.Commits != y.Commits {
			return y.Commits - x.Commits
		}
		return strings.Compare(x.root, y.root)
	})
	out := make([]OwnerGroup, 0, len(kept))
	for _, g := range kept {
		out = append(out, g.OwnerGroup)
	}
	return out
}

// scatteredWorkOf finds the regular contributors whose work spreads over
// many communities, none dominant, when most of the regular contributors
// keep to one.
func scatteredWorkOf(perAuthor map[string]map[string]int, totalOf map[string]int) []ScatteredWork {
	type reading struct {
		author string
		work   ScatteredWork
	}
	scattered := []reading{}
	homed, regular := 0, 0
	for _, author := range slices.Sorted(maps.Keys(perAuthor)) {
		total := totalOf[author]
		if total < ownershipRegularCommits {
			continue
		}
		regular++
		ids := slices.SortedFunc(maps.Keys(perAuthor[author]), func(x, y string) int {
			if d := perAuthor[author][y] - perAuthor[author][x]; d != 0 {
				return d
			}
			return compareIDs(x, y)
		})
		top := float64(perAuthor[author][ids[0]]) / float64(total)
		if top >= ownershipHomeShare {
			homed++
			continue
		}
		reach := []string{}
		for _, id := range ids {
			if perAuthor[author][id] >= ownershipScatteredMinEach {
				reach = append(reach, id)
			}
		}
		if len(reach) >= ownershipScatteredReach && top < ownershipScatteredShare {
			scattered = append(scattered, reading{author: author, work: ScatteredWork{Communities: reach, Commits: total, TopShare: top}})
		}
	}
	if homed < ownershipMinHomed || 2*homed <= regular {
		return nil
	}
	slices.SortFunc(scattered, func(x, y reading) int {
		if x.work.Commits != y.work.Commits {
			return y.work.Commits - x.work.Commits
		}
		return cmp.Compare(x.author, y.author)
	})
	out := make([]ScatteredWork, 0, len(scattered))
	for _, s := range scattered {
		out = append(out, s.work)
	}
	return out
}

// ownershipFindingsOf writes down where the people working on the code split
// it otherwise than the dependencies do.
func ownershipFindingsOf(cm *CommunityMetrics) []CommunityFinding {
	findings := []CommunityFinding{}
	if cm == nil || !cm.HistoryAvailable {
		return findings
	}
	byID := map[string]*Community{}
	for _, c := range cm.Communities {
		byID[c.ID] = c
	}

	// 1. Communities split between groups that never meet.
	split := []*Community{}
	for _, c := range cm.Communities {
		if c.Shared || c.Size < spreadMinUnits || len(c.OwnerGroups) < 2 {
			continue
		}
		split = append(split, c)
	}
	slices.SortStableFunc(split, func(x, y *Community) int {
		if x.HistoryCommits != y.HistoryCommits {
			return y.HistoryCommits - x.HistoryCommits
		}
		return compareIDs(x.ID, y.ID)
	})
	for i, c := range split {
		if i >= maxHistoryFindingsPerKind {
			break
		}
		parts := make([]string, 0, 3)
		for j, g := range c.OwnerGroups {
			if j == 3 {
				break
			}
			files := "files"
			if j > 0 {
				files = "other files"
			}
			parts = append(parts, fmt.Sprintf("%d from %s working on %d %s", g.Commits, people(g.People), g.Files, files))
		}
		findings = append(findings, CommunityFinding{
			Kind:  "ownership-split",
			Title: fmt.Sprintf("%s is changed by %d groups who never touch the same files", c.ShortName, len(c.OwnerGroups)),
			Detail: fmt.Sprintf("Of the commits touching it this year, %s; no one changed files on both sides. Either it holds two modules the dependencies tie together, or the knowledge of it is split: a change crossing the line needs both groups.",
				joinNames(parts)),
			Communities: []string{c.ID},
			Category:    "cohesion",
		})
	}

	// 2. Work spreading over many communities.
	for i, s := range cm.ScatteredWork {
		if i >= maxHistoryFindingsPerKind {
			break
		}
		names := make([]string, 0, maxScatteredNamed)
		for j, id := range s.Communities {
			if j == maxScatteredNamed {
				names = append(names, fmt.Sprintf("%d more", len(s.Communities)-maxScatteredNamed))
				break
			}
			if c := byID[id]; c != nil {
				names = append(names, c.ShortName)
			}
		}
		findings = append(findings, CommunityFinding{
			Kind:  "ownership-scattered",
			Title: fmt.Sprintf("One stream of work spans %d communities", len(s.Communities)),
			Detail: fmt.Sprintf("%d commits of one regular contributor spread over %s, none taking more than %d%% of them, while other regular contributors keep to one community. Either the work is cross-cutting by nature (an upgrade, a convention applied everywhere), or to whoever changes them these communities are one module.",
				s.Commits, joinNames(names), int(s.TopShare*100+0.5)),
			Communities: s.Communities,
			Category:    "cohesion",
		})
	}
	return findings
}

// people says "one person" or "3 people".
func people(n int) string {
	if n == 1 {
		return "one person"
	}
	return fmt.Sprintf("%d people", n)
}
