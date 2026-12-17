package cribelo

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Files that keep changing together are coupled whether or not a reference
// joins them. When a change touches a file and leaves out the one that came
// along in most of its past commits, the reader may be looking at half a
// change. The rules are the ones of Zimmermann et al., "Mining Version
// Histories to Guide Software Changes" (ICSE 2004): over the commits of a
// window, the rule A → B has a support, the commits that touched both, and a
// confidence, that support over the commits that touched A.
const (
	// coChangeWindow is the span of history the rules are mined on. A
	// shorter window states fewer rules and more of them right: on the
	// bench, 90 days gave a better pooled precision than 365 at every
	// support from 3 and confidence from 0.8.
	coChangeWindow int64 = 90 * 24 * 3600
	// coChangeMaxCommits bounds the one git call of a plan.
	coChangeMaxCommits = 5000
	// coChangeBulk is the number of files above which a commit is a bulk
	// change (a reformat, a rename, a mass import) and says nothing about
	// which files go together. The communities of ast-metrics use the
	// same bound.
	coChangeBulk = 30
)

// CoChangeThresholds are the bounds a rule must reach to be stated.
type CoChangeThresholds struct {
	// MinSupport is the number of commits that touched both files.
	MinSupport int `json:"min_support"`
	// MinConfidence is the share of the commits touching the changed file
	// that touched its partner as well.
	MinConfidence float64 `json:"min_confidence"`
	// MaxFacts is the number of partners stated for a whole change.
	MaxFacts int `json:"max_facts"`
}

// DefaultCoChange are the thresholds chosen with BacktestCoChange, for
// precision first: a partner named for nothing costs the reader's trust.
// On seven repositories, leaving one file out of each of their last
// thousand commits, these bring the file back in 42% of the partners they
// name (pooled; from 10% to 91% on the five that named any), and find 1.3%
// of the files left out. No threshold did much better: the fact stays off
// by default.
var DefaultCoChange = CoChangeThresholds{MinSupport: 5, MinConfidence: 0.9, MaxFacts: 1}

// coFile is one file of a commit, as git log --name-status tells it.
type coFile struct {
	status    byte // A, M, D, R, C, T
	path, old string
}

// coCommit is one commit of the co-change log.
type coCommit struct {
	time  int64
	files []coFile
}

// coChangeLog reads the non-merge commits reachable from ref made at or
// after since, newest max of them, and returns them oldest first. Renames
// are detected so that a file keeps its past under its new name.
func (r *Repo) coChangeLog(ref string, since int64, max int) ([]coCommit, error) {
	args := []string{"log", ref, "--no-merges", "-M", "--name-status", "--format=%x01%ct"}
	if since > 0 {
		args = append(args, "--since="+time.Unix(since, 0).UTC().Format(time.RFC3339))
	}
	if max > 0 {
		args = append(args, "-n", strconv.Itoa(max))
	}
	out, err := r.git(args...)
	if err != nil {
		return nil, err
	}
	return parseCoChangeLog(out), nil
}

// parseCoChangeLog reads git log --name-status output, newest commit first,
// and returns the commits oldest first.
func parseCoChangeLog(out string) []coCommit {
	var commits []coCommit
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "\x01") {
			t, _ := strconv.ParseInt(strings.TrimSpace(line[1:]), 10, 64)
			commits = append(commits, coCommit{time: t})
			continue
		}
		if line == "" || len(commits) == 0 {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) < 2 || fields[0] == "" {
			continue
		}
		f := coFile{status: fields[0][0], path: fields[len(fields)-1]}
		if (f.status == 'R' || f.status == 'C') && len(fields) == 3 {
			f.old = fields[1]
		}
		c := &commits[len(commits)-1]
		c.files = append(c.files, f)
	}
	for i, j := 0, len(commits)-1; i < j; i, j = i+1, j-1 {
		commits[i], commits[j] = commits[j], commits[i]
	}
	return commits
}

// lineage gives a stable number to a file across its renames: a file
// renamed keeps the number of its old path. Commits must be fed oldest
// first.
type lineage struct {
	ids   map[string]int // current path -> id
	paths []string       // id -> current path, "" once deleted
}

func newLineage() *lineage { return &lineage{ids: map[string]int{}} }

func (l *lineage) id(p string) int {
	if id, ok := l.ids[p]; ok {
		return id
	}
	id := len(l.paths)
	l.ids[p] = id
	l.paths = append(l.paths, p)
	return id
}

// apply follows one commit and returns the ids of its files, the deleted
// ones included, with whether each existed before the commit.
func (l *lineage) apply(c coCommit) (ids []int, existed []bool) {
	for _, f := range c.files {
		var id int
		before := false
		switch {
		case f.status == 'R' && f.old != "":
			var known bool
			before = true
			if id, known = l.ids[f.old]; !known {
				id = l.id(f.path)
			} else {
				delete(l.ids, f.old)
				l.ids[f.path] = id
				l.paths[id] = f.path
			}
		case f.status == 'D':
			before = true
			id = l.id(f.path)
			delete(l.ids, f.path)
			l.paths[id] = ""
		default:
			// A file the log does not reach back to existed all the same
			// when the commit modifies it.
			id = l.id(f.path)
			before = f.status != 'A' && f.status != 'C'
		}
		ids = append(ids, id)
		existed = append(existed, before)
	}
	return ids, existed
}

// coIndex counts, over a sliding window of commits, how many commits touched
// each file and each pair of files.
type coIndex struct {
	commits map[int]int
	pairs   map[int]map[int]int
	queue   []coEntry
}

type coEntry struct {
	time int64
	ids  []int
}

func newCoIndex() *coIndex {
	return &coIndex{commits: map[int]int{}, pairs: map[int]map[int]int{}}
}

// add counts a commit; a bulk commit is left out.
func (x *coIndex) add(t int64, ids []int) {
	ids = uniqueInts(ids)
	if len(ids) == 0 || len(ids) > coChangeBulk {
		return
	}
	x.queue = append(x.queue, coEntry{t, ids})
	x.count(ids, 1)
}

// expire forgets the commits made before a time.
func (x *coIndex) expire(before int64) {
	n := 0
	for n < len(x.queue) && x.queue[n].time < before {
		x.count(x.queue[n].ids, -1)
		n++
	}
	x.queue = x.queue[n:]
}

func (x *coIndex) count(ids []int, delta int) {
	for _, a := range ids {
		x.commits[a] += delta
		if x.commits[a] == 0 {
			delete(x.commits, a)
		}
		for _, b := range ids {
			if a == b {
				continue
			}
			m := x.pairs[a]
			if m == nil {
				m = map[int]int{}
				x.pairs[a] = m
			}
			m[b] += delta
			if m[b] == 0 {
				delete(m, b)
			}
		}
	}
}

// coRule is a partner a changed file leaves out.
type coRule struct {
	from, to   int
	both, seen int
}

func (r coRule) confidence() float64 { return float64(r.both) / float64(r.seen) }

// partners lists, for the files of a change that sources accepts, the
// files outside the change they went with in at least minSupport commits
// and a share minConfidence of theirs, keeping for each partner the
// strongest rule, strongest first. alive tells a partner that still exists.
func (x *coIndex) partners(change []int, sources func(id int) bool, alive func(id int) bool, minSupport int, minConfidence float64) []coRule {
	in := map[int]bool{}
	for _, id := range change {
		in[id] = true
	}
	best := map[int]coRule{}
	for _, a := range uniqueInts(change) {
		if !sources(a) {
			continue
		}
		seen := x.commits[a]
		if seen == 0 {
			continue
		}
		for b, both := range x.pairs[a] {
			if in[b] || both < minSupport || float64(both) < minConfidence*float64(seen) || !alive(b) {
				continue
			}
			r := coRule{from: a, to: b, both: both, seen: seen}
			if old, ok := best[b]; !ok || stronger(r, old) {
				best[b] = r
			}
		}
	}
	rules := make([]coRule, 0, len(best))
	for _, r := range best {
		rules = append(rules, r)
	}
	sort.Slice(rules, func(i, j int) bool { return stronger(rules[i], rules[j]) })
	return rules
}

// stronger orders rules by confidence, then support, then ids: the order
// is total, so the facts do not depend on map iteration.
func stronger(a, b coRule) bool {
	if a.both*b.seen != b.both*a.seen {
		return a.both*b.seen > b.both*a.seen
	}
	if a.both != b.both {
		return a.both > b.both
	}
	if a.to != b.to {
		return a.to < b.to
	}
	return a.from < b.from
}

func uniqueInts(ids []int) []int {
	seen := make(map[int]bool, len(ids))
	out := ids[:0:0]
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// coChangeSource tells a file a co-change fact may be stated on: code in a
// parsed language, neither a test nor generated.
func coChangeSource(p string) bool {
	return analyzedExtensions[strings.ToLower(path.Ext(p))] && !IsTestPath(p) && !IsGeneratedPath(p)
}

// coChangePartner tells a file worth naming as a forgotten partner: not
// generated, since a lock file follows its manifest whatever the reader does.
func coChangePartner(p string) bool { return p != "" && !IsGeneratedPath(p) }

// coChangeFacts states, for the code files of a change, the files they
// went with in most of their recent commits and that the change
// leaves alone. The history is the one of the base: the commits of the
// change itself say nothing about what it forgot. One git call.
func coChangeFacts(repo *Repo, baseSha string, changes []Change, exists func(rel string) bool, now int64, th CoChangeThresholds) []Fact {
	if repo == nil || baseSha == "" || th.MaxFacts <= 0 {
		return nil
	}
	sources := false
	for _, c := range changes {
		if c.Status != 'D' && coChangeSource(c.Path) {
			sources = true
			break
		}
	}
	if !sources {
		return nil
	}
	log, err := repo.coChangeLog(baseSha, now-coChangeWindow, coChangeMaxCommits)
	if err != nil {
		return nil
	}
	lin := newLineage()
	index := newCoIndex()
	for _, c := range log {
		ids, _ := lin.apply(c)
		index.add(c.time, ids)
	}
	// The change is named by its paths at the base: a file it renames is
	// looked up under its old path.
	var change []int
	head := map[int]string{}
	for _, c := range changes {
		for _, p := range []string{c.OldPath, c.Path} {
			if id, ok := lin.ids[p]; ok && p != "" {
				change = append(change, id)
				if c.Status != 'D' {
					head[id] = c.Path
				}
			}
		}
	}
	isSource := func(id int) bool {
		p, ok := head[id]
		return ok && coChangeSource(p)
	}
	alive := func(id int) bool {
		p := lin.paths[id]
		return coChangePartner(p) && (exists == nil || exists(p))
	}
	rules := index.partners(change, isSource, alive, th.MinSupport, th.MinConfidence)
	if len(rules) > th.MaxFacts {
		rules = rules[:th.MaxFacts]
	}
	facts := make([]Fact, 0, len(rules))
	for _, r := range rules {
		from, to := head[r.from], lin.paths[r.to]
		facts = append(facts, newFact(FactCoChange, from, []string{to}, coChangeText(from, to, r.both, r.seen)))
	}
	return facts
}

// coChangeText words one rule.
func coChangeText(from, to string, both, seen int) string {
	return fmt.Sprintf("%s changed with %s in %d of its %d commits of the last %d days; this change leaves it alone",
		code(path.Base(from)), code(to), both, seen, coChangeWindow/(24*3600))
}
