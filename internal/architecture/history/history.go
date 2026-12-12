// Package history follows an architecture through the commits of a
// repository: what it looked like at regular intervals, and which commit
// brought each dependency that goes against its layers today.
package history

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/render"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Commit is a commit of the line of history that is followed.
type Commit struct {
	Sha  string
	Time int64
}

// Point is the architecture at one commit.
type Point struct {
	Commit
	Files, Lines       int
	Components, Layers int
	// Tangled counts the components caught in a cycle; Against and Imports
	// the dependencies that go against the layers, and the imports they
	// are made of.
	Tangled, Against, Imports int
	// Heirs holds the code that, at that commit, sat in a component since
	// renamed or merged, counted for the component of today it became.
	// Gone is the code that belongs to no component of today.
	Heirs map[string]int `json:"-"`
	Gone  int            `json:"-"`
	// View is the map at that commit, kept when pictures are asked for.
	View *arch.View `json:"-"`
}

// Origin tells where a dependency that goes against the layers comes from.
type Origin struct {
	From, To string
	Imports  int
	Samples  [][2]string
	// Older tells that the dependency was already there at the first point.
	Older   bool
	Commit  Commit
	Author  string
	Subject string
}

// Born tells when a component of today's map first held code.
type Born struct {
	ID    string
	Since int64
	Older bool
}

// Story is the history of an architecture.
type Story struct {
	Points  []Point
	Origins []Origin
	Born    []Born
	// Events tell what happened to the shape of the project on the way.
	Events []Event
	// Head is the code of the last point.
	Head *arch.Model `json:"-"`
}

// Options tunes Run.
type Options struct {
	Points int
	Since  time.Duration
	Budget int
	// Pictures keeps a drawing of every point.
	Pictures bool
	Progress io.Writer
}

func commits(r *repo.Repo, since time.Duration) ([]Commit, error) {
	args := []string{"log", "--first-parent", "--format=%H %ct", "HEAD"}
	if since > 0 {
		args = append(args, "--since="+strconv.FormatInt(time.Now().Add(-since).Unix(), 10))
	}
	out, err := r.Git_(args...)
	if err != nil {
		return nil, err
	}
	var list []Commit
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		sha, stamp, ok := strings.Cut(line, " ")
		if !ok {
			continue
		}
		t, _ := strconv.ParseInt(stamp, 10, 64)
		list = append(list, Commit{sha, t})
	}
	// Oldest first.
	for i, j := 0, len(list)-1; i < j; i, j = i+1, j-1 {
		list[i], list[j] = list[j], list[i]
	}
	return list, nil
}

// pick chooses the moments a story is read at: the last commit of every
// month, and the last commit of all. A month that is over keeps its moment
// for good, so what was read from it is read once. A story too short to
// hold four months is read at points evenly spread instead.
func pick(list []Commit, n int) []int {
	if len(list) <= n {
		all := make([]int, len(list))
		for i := range all {
			all[i] = i
		}
		return all
	}
	var monthly []int
	for i := range list {
		month := time.Unix(list[i].Time, 0).UTC().Format("2006-01")
		if i+1 == len(list) || time.Unix(list[i+1].Time, 0).UTC().Format("2006-01") != month {
			monthly = append(monthly, i)
		}
	}
	// The month that is running has two ends, its last commit and the last
	// commit of all, which are the same.
	if len(monthly) >= 4 {
		if len(monthly) > n+1 {
			monthly = monthly[len(monthly)-n-1:]
		}
		return monthly
	}
	first, last := list[0].Time, list[len(list)-1].Time
	var picked []int
	at := 0
	for k := 0; k < n; k++ {
		want := first + (last-first)*int64(k)/int64(n-1)
		for at+1 < len(list) && list[at+1].Time <= want {
			at++
		}
		if len(picked) == 0 || picked[len(picked)-1] != at {
			picked = append(picked, at)
		}
	}
	if picked[len(picked)-1] != len(list)-1 {
		picked = append(picked, len(list)-1)
	}
	return picked
}

type pair struct{ from, to string }

// Run reads the history of the branch that is checked out.
func Run(r *repo.Repo, opts Options) (*Story, error) {
	list, err := commits(r, opts.Since)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("no commit in that period")
	}
	say := func(format string, args ...any) {
		if opts.Progress != nil {
			fmt.Fprintf(opts.Progress, format, args...)
		}
	}
	// Commits are read several at a time, each reader in a tree of its own.
	// Each reader keeps a parsed tree in memory, close to half a gigabyte
	// on thirteen thousand files: a third reader costs that and gains no
	// time, the resolution of the imports being what is left to wait for.
	readers := runtime.NumCPU() / 2
	if readers > 2 {
		readers = 2
	}
	if asked, err := strconv.Atoi(os.Getenv("AST_METRICS_ARCHITECTURE_READERS")); err == nil && asked > 0 {
		readers = asked
	}
	if readers < 1 {
		readers = 1
	}
	slots := make(chan string, readers)
	for i := 0; i < readers; i++ {
		slots <- fmt.Sprintf("history-%d", i)
	}
	model := func(sha, slot string) (*arch.Model, error) {
		graph, err := r.At(sha, slot)
		if err != nil {
			return nil, err
		}
		return arch.Build(graph, arch.Options{}), nil
	}

	// Today comes first: its map is the one the past is read against.
	head, err := model(list[len(list)-1].Sha, "history-0")
	if err != nil {
		return nil, err
	}
	today := head.Map("", opts.Budget)
	layers := today.Layers()
	var ids []string
	for _, n := range today.Nodes {
		ids = append(ids, n.ID)
	}
	var wanted []pair
	story := &Story{Head: head}
	for _, e := range render.Against(today, layers) {
		wanted = append(wanted, pair{today.Nodes[e.From].ID, today.Nodes[e.To].ID})
		story.Origins = append(story.Origins, Origin{From: today.Nodes[e.From].ID, To: today.Nodes[e.To].ID, Imports: e.Imports, Samples: e.Samples})
	}
	// present tells which of today's dependencies against the layers a
	// model already has.
	present := func(m *arch.Model) map[pair]bool {
		found := map[pair]bool{}
		v := m.Cover("", ids)
		for _, e := range v.Edges {
			found[pair{v.Nodes[e.From].ID, v.Nodes[e.To].ID}] = true
		}
		return found
	}

	picked := pick(list, opts.Points)
	seen := make([]map[pair]bool, len(picked))
	born := map[string]int{}
	var previous *arch.Model
	var knots map[pair]bool
	// then keeps, per point, the size of every place that held code, and
	// heir where the code of a place went.
	var sizesAt []map[string]int
	heir := map[string]string{}
	say("\r  reading %d moments of the history", len(picked))
	models := make([]*arch.Model, len(picked))
	failed := make([]error, len(picked))
	var reading sync.WaitGroup
	for k, index := range picked {
		if index == len(list)-1 {
			models[k] = head
			continue
		}
		reading.Add(1)
		go func(k int, sha string) {
			defer reading.Done()
			slot := <-slots
			defer func() { slots <- slot }()
			models[k], failed[k] = model(sha, slot)
		}(k, list[index].Sha)
	}
	reading.Wait()
	for _, err := range failed {
		if err != nil {
			return nil, err
		}
	}
	for k, index := range picked {
		m := models[k]
		models[k] = nil
		// The past is read with today's components, those that existed
		// then: the same cut all along, so that the points compare.
		var then []string
		for _, id := range ids {
			if m.Exists(id) {
				then = append(then, id)
			}
		}
		v := m.Cover(today.Dir, then)
		l := v.Layers()
		p := Point{Commit: list[index], Files: len(m.Files), Lines: m.Lines(""), Components: len(v.Nodes), Layers: l.Height}
		for _, t := range l.Tangles {
			p.Tangled += len(t)
		}
		tied := map[pair]bool{}
		for _, e := range render.Against(v, l) {
			p.Against++
			p.Imports += e.Imports
			tied[pair{v.Nodes[e.From].ID, v.Nodes[e.To].ID}] = true
		}
		if previous != nil {
			happened := between(k, previous, m, opts.Budget, renames(r, list[picked[k-1]].Sha, list[index].Sha))
			for _, e := range happened {
				if e.Kind == Renamed || e.Kind == Merged {
					heir[arch.Place(e.From[0])] = arch.Place(e.To[0])
				}
			}
			story.Events = append(story.Events, condense(happened)...)
			// A knot is untied when the dependency itself is gone, not
			// when the order of the layers merely changed around it.
			linked := map[pair]bool{}
			for _, e := range v.Edges {
				linked[pair{v.Nodes[e.From].ID, v.Nodes[e.To].ID}] = true
			}
			var loose []pair
			for knot := range knots {
				if !linked[knot] && m.Has(arch.Place(knot.from)) && m.Has(arch.Place(knot.to)) {
					loose = append(loose, knot)
				}
			}
			sort.Slice(loose, func(i, j int) bool { return loose[i].from+loose[i].to < loose[j].from+loose[j].to })
			for _, knot := range loose {
				story.Events = append(story.Events, Event{Moment: k, Kind: Untied, From: []string{knot.from}, To: []string{knot.to}})
			}
		}
		previous, knots = m, tied
		sizes := map[string]int{}
		for _, n := range m.Map("", opts.Budget).Nodes {
			sizes[arch.Place(n.ID)] += n.Lines
		}
		sizesAt = append(sizesAt, sizes)
		if opts.Pictures {
			p.View = v
		}
		story.Points = append(story.Points, p)
		seen[k] = present(m)
		for _, id := range ids {
			if _, ok := born[id]; !ok && m.Has(id) {
				born[id] = k
			}
		}
	}
	say("\r                                              \r")
	// The code of a place that was renamed is the past of what it became.
	for k := range story.Points {
		p := &story.Points[k]
		p.Heirs = map[string]int{}
		covered := 0
		if p.View != nil {
			for _, n := range p.View.Nodes {
				covered += n.Lines
			}
		}
		for place, lines := range sizesAt[k] {
			final := place
			for hops := 0; hops < 20; hops++ {
				// The longest renamed place that holds this one carries it along.
				best := ""
				for old := range heir {
					if (final == old || strings.HasPrefix(final, old+"/")) && len(old) > len(best) {
						best = old
					}
				}
				if best == "" {
					break
				}
				final = heir[best] + final[len(best):]
			}
			if final == place {
				continue
			}
			for _, id := range ids {
				today := arch.Place(id)
				if (final == today || strings.HasPrefix(final, today+"/")) && place != today && !strings.HasPrefix(place, today+"/") {
					p.Heirs[id] += lines
					covered += lines
					break
				}
			}
		}
		if p.Gone = p.Lines - covered; p.Gone < 0 {
			p.Gone = 0
		}
	}
	for _, id := range ids {
		k, ok := born[id]
		if !ok {
			continue
		}
		story.Born = append(story.Born, Born{ID: id, Since: list[picked[k]].Time, Older: k == 0})
	}
	sort.SliceStable(story.Born, func(i, j int) bool { return story.Born[i].Since > story.Born[j].Since })

	// A dependency is traced to the last interval where it appeared, then
	// to the commit, by cutting the interval in two until one is left.
	// Dependencies that appeared in the same interval share the cuts.
	intervals := map[int][]int{}
	for i, w := range wanted {
		last := -1
		for k := range picked {
			if !seen[k][w] {
				last = k
			}
		}
		if last == -1 {
			story.Origins[i].Older = true
			story.Origins[i].Commit = list[picked[0]]
			continue
		}
		if last == len(picked)-1 {
			continue
		}
		intervals[last] = append(intervals[last], i)
	}
	var search func(slot string, lo, hi int, which []int) error
	search = func(slot string, lo, hi int, which []int) error {
		// absent at lo, present at hi
		if hi-lo <= 1 {
			for _, i := range which {
				story.Origins[i].Commit = list[hi]
			}
			return nil
		}
		mid := (lo + hi) / 2
		m, err := model(list[mid].Sha, slot)
		if err != nil {
			return err
		}
		found := present(m)
		var before, after []int
		for _, i := range which {
			if found[wanted[i]] {
				before = append(before, i)
			} else {
				after = append(after, i)
			}
		}
		if len(before) > 0 {
			if err := search(slot, lo, mid, before); err != nil {
				return err
			}
		}
		if len(after) > 0 {
			return search(slot, mid, hi, after)
		}
		return nil
	}
	say("\r  tracing %d dependencies to their commit   ", len(wanted))
	var tracing sync.WaitGroup
	traced := make(chan error, len(intervals))
	for k, which := range intervals {
		tracing.Add(1)
		go func(k int, which []int) {
			defer tracing.Done()
			slot := <-slots
			defer func() { slots <- slot }()
			traced <- search(slot, picked[k], picked[k+1], which)
		}(k, which)
	}
	tracing.Wait()
	close(traced)
	for err := range traced {
		if err != nil {
			return nil, err
		}
	}
	say("\r                                              \r")
	for i := range story.Origins {
		o := &story.Origins[i]
		if o.Commit.Sha == "" || o.Older {
			continue
		}
		if out, err := r.Git_("show", "-s", "--format=%an%x00%s", o.Commit.Sha); err == nil {
			o.Author, o.Subject, _ = strings.Cut(strings.TrimSpace(out), "\x00")
		}
	}
	sort.SliceStable(story.Origins, func(i, j int) bool { return story.Origins[i].Commit.Time > story.Origins[j].Commit.Time })
	return story, nil
}
