package cribelo

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CoChangeBacktestOptions drive the replay of the co-change rules.
type CoChangeBacktestOptions struct {
	// Ref is the line whose commits are replayed; empty means the default branch.
	Ref string
	// Max is the number of commits evaluated, the most recent ones.
	Max int
	// Window is the span the rules are mined on; zero is the plan's.
	Window int64
	// FollowUp is the span after a commit in which a partner touched by a
	// later commit counts as caught up; zero means seven days.
	FollowUp int64
	// Supports, Confidences and MaxFacts span the grid of thresholds;
	// empty ones get a default grid.
	Supports    []int
	Confidences []float64
	MaxFacts    []int
}

// CoChangeRow measures one set of thresholds.
type CoChangeRow struct {
	CoChangeThresholds
	// Queries are the commits replayed with one of their files left out:
	// a file that existed before the commit, the rest of the commit being
	// the change. Hits count the queries whose left-out file is among the
	// partners stated; Predictions every partner stated.
	Queries     int     `json:"queries"`
	Predictions int     `json:"predictions"`
	Hits        int     `json:"hits"`
	Precision   float64 `json:"precision"`
	Recall      float64 `json:"recall"`
	// TestQueries, TestPredictions and TestHits are the same where the
	// partner, left out or stated, is a test.
	TestQueries     int `json:"test_queries"`
	TestPredictions int `json:"test_predictions"`
	TestHits        int `json:"test_hits"`
	// CodePredictions and CodeHits are the same where the partner stated
	// is code in a parsed language, not a test.
	CodePredictions int `json:"code_predictions"`
	CodeHits        int `json:"code_hits"`
	// Intact are the commits replayed whole, as they landed: a partner
	// stated on one is a false alarm unless the commit did forget it.
	// Alarmed counts those with at least one partner stated, Facts the
	// partners.
	Intact  int     `json:"intact"`
	Alarmed int     `json:"alarmed"`
	Alarm   float64 `json:"alarm_rate"`
	Facts   int     `json:"facts"`
	// Of the partners stated on intact commits whose future is known,
	// FollowedUp were touched by another commit within FollowUp, Control
	// within the same span a month later: the gap is what the fact sees of
	// forgotten partners.
	Judged     int `json:"judged"`
	FollowedUp int `json:"followed_up"`
	Control    int `json:"control"`
	// Source counts the same partners whose changed file, rather than the
	// partner, was touched again within FollowUp: a file in the middle of a
	// burst of work is touched again whether or not anything was forgotten.
	Source     int     `json:"source"`
	FollowRate float64 `json:"follow_rate"`
	CtrlRate   float64 `json:"control_rate"`
}

// CoChangeBacktest is the leave-one-out replay of the co-change rules.
type CoChangeBacktest struct {
	Ref      string        `json:"ref"`
	Window   int64         `json:"window"`
	Commits  int           `json:"commits"`
	Bulk     int           `json:"bulk"`
	From     int64         `json:"from"`
	To       int64         `json:"to"`
	Rows     []CoChangeRow `json:"rows"`
	Duration string        `json:"duration"`
}

// BacktestCoChange replays the last commits of a line: each one is judged
// with the rules mined from the commits before it only, so nothing it or
// its successors did leaks into the rules. A commit is replayed once per
// file that existed before it, with that file left out (does a rule bring
// it back?), and once whole (does a rule state a partner the commit did
// not forget?).
func BacktestCoChange(repo *Repo, opts CoChangeBacktestOptions) (*CoChangeBacktest, error) {
	started := time.Now()
	var err error
	if opts.Ref == "" {
		if opts.Ref, err = repo.DefaultBranch(); err != nil {
			return nil, err
		}
	}
	if opts.Max <= 0 {
		opts.Max = 1000
	}
	if opts.Window <= 0 {
		opts.Window = coChangeWindow
	}
	if opts.FollowUp <= 0 {
		opts.FollowUp = 7 * 24 * 3600
	}
	if len(opts.Supports) == 0 {
		opts.Supports = []int{2, 3, 4, 5, 8}
	}
	if len(opts.Confidences) == 0 {
		opts.Confidences = []float64{0.5, 0.6, 0.7, 0.8, 0.9, 1.0}
	}
	if len(opts.MaxFacts) == 0 {
		opts.MaxFacts = []int{1, 3}
	}
	// The oldest commit evaluated, then its window before it.
	out, err := repo.git("log", opts.Ref, "--no-merges", "--format=%ct", "-n", strconv.Itoa(opts.Max))
	if err != nil {
		return nil, err
	}
	times := strings.Fields(out)
	if len(times) == 0 {
		return &CoChangeBacktest{Ref: opts.Ref, Window: opts.Window}, nil
	}
	first, _ := strconv.ParseInt(times[len(times)-1], 10, 64)
	log, err := repo.coChangeLog(opts.Ref, first-opts.Window, 0)
	if err != nil {
		return nil, err
	}
	result := replayCoChange(log, len(times), opts)
	result.Ref = opts.Ref
	result.Duration = time.Since(started).Round(time.Millisecond).String()
	return result, nil
}

// replayCoChange is the replay on a log, oldest commit first, the last
// evaluated commits of it judged.
func replayCoChange(log []coCommit, evaluated int, opts CoChangeBacktestOptions) *CoChangeBacktest {
	type entry struct {
		time    int64
		ids     []int
		paths   []string
		status  []byte
		existed []bool
	}
	lin := newLineage()
	entries := make([]entry, len(log))
	touches := map[int][]int64{}
	for i, c := range log {
		ids, existed := lin.apply(c)
		e := entry{time: c.time, ids: ids, existed: existed}
		for _, f := range c.files {
			e.paths = append(e.paths, f.path)
			e.status = append(e.status, f.status)
		}
		entries[i] = e
		for _, id := range uniqueInts(ids) {
			touches[id] = append(touches[id], c.time)
		}
	}
	var last int64
	if len(entries) > 0 {
		last = entries[len(entries)-1].time
	}
	touchedIn := func(id int, from, to int64) bool {
		ts := touches[id]
		k := sort.Search(len(ts), func(i int) bool { return ts[i] > from })
		return k < len(ts) && ts[k] <= to
	}

	type grid struct {
		s int
		c float64
		k int
	}
	var cells []grid
	for _, k := range opts.MaxFacts {
		for _, s := range opts.Supports {
			for _, c := range opts.Confidences {
				cells = append(cells, grid{s, c, k})
			}
		}
	}
	rows := make([]CoChangeRow, len(cells))
	for i, g := range cells {
		rows[i].CoChangeThresholds = CoChangeThresholds{MinSupport: g.s, MinConfidence: g.c, MaxFacts: g.k}
	}
	minS, minC := opts.Supports[0], opts.Confidences[0]
	for _, s := range opts.Supports {
		minS = minInt(minS, s)
	}
	for _, c := range opts.Confidences {
		if c < minC {
			minC = c
		}
	}
	// keep filters rules, strongest first, by one cell of the grid.
	keep := func(rules []coRule, g grid) []coRule {
		var out []coRule
		for _, r := range rules {
			if len(out) == g.k {
				break
			}
			if r.both >= g.s && float64(r.both) >= g.c*float64(r.seen) {
				out = append(out, r)
			}
		}
		return out
	}

	result := &CoChangeBacktest{Window: opts.Window}
	index := newCoIndex()
	current := map[int]string{}
	start := len(entries) - evaluated
	for i, e := range entries {
		index.expire(e.time - opts.Window)
		unique := uniqueInts(e.ids)
		if i >= start {
			if len(unique) > coChangeBulk {
				result.Bulk++
			} else if len(unique) > 0 {
				result.Commits++
				if result.From == 0 {
					result.From = e.time
				}
				result.To = e.time
				pathOf := map[int]string{}
				for k, id := range e.ids {
					if e.status[k] != 'D' {
						pathOf[id] = e.paths[k]
					}
				}
				source := func(id int) bool { return coChangeSource(pathOf[id]) }
				alive := func(id int) bool { return coChangePartner(current[id]) }

				// Left out, one file at a time.
				if len(unique) >= 2 {
					for k, x := range e.ids {
						if !e.existed[k] || e.status[k] == 'D' {
							continue
						}
						query := make([]int, 0, len(e.ids)-1)
						for _, id := range e.ids {
							if id != x {
								query = append(query, id)
							}
						}
						rules := index.partners(query, source, alive, minS, minC)
						xTest := IsTestPath(e.paths[k])
						for j, g := range cells {
							row := &rows[j]
							row.Queries++
							if xTest {
								row.TestQueries++
							}
							for _, r := range keep(rules, g) {
								row.Predictions++
								test := IsTestPath(current[r.to])
								code := coChangeSource(current[r.to])
								if test {
									row.TestPredictions++
								}
								if code {
									row.CodePredictions++
								}
								if r.to == x {
									row.Hits++
									if test {
										row.TestHits++
									}
									if code {
										row.CodeHits++
									}
								}
							}
						}
					}
				}

				// Whole.
				rules := index.partners(unique, source, alive, minS, minC)
				known := e.time+30*24*3600+opts.FollowUp <= last
				for j, g := range cells {
					row := &rows[j]
					row.Intact++
					kept := keep(rules, g)
					if len(kept) > 0 {
						row.Alarmed++
					}
					row.Facts += len(kept)
					if !known {
						continue
					}
					for _, r := range kept {
						row.Judged++
						if touchedIn(r.to, e.time, e.time+opts.FollowUp) {
							row.FollowedUp++
						}
						if touchedIn(r.from, e.time, e.time+opts.FollowUp) {
							row.Source++
						}
						if touchedIn(r.to, e.time+30*24*3600, e.time+30*24*3600+opts.FollowUp) {
							row.Control++
						}
					}
				}
			}
		}
		index.add(e.time, e.ids)
		for k, id := range e.ids {
			if e.status[k] == 'D' {
				delete(current, id)
			} else {
				current[id] = e.paths[k]
			}
		}
	}
	for i := range rows {
		r := &rows[i]
		r.Precision = ratio(r.Hits, r.Predictions)
		r.Recall = ratio(r.Hits, r.Queries)
		r.Alarm = ratio(r.Alarmed, r.Intact)
		r.FollowRate = ratio(r.FollowedUp, r.Judged)
		r.CtrlRate = ratio(r.Control, r.Judged)
	}
	result.Rows = rows
	return result
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// JSON renders the replay.
func (b *CoChangeBacktest) JSON() (string, error) {
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return "", err
	}
	return string(data) + "\n", nil
}

// Table renders the replay as a fixed-width table, one row per thresholds.
func (b *CoChangeBacktest) Table() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d commits (%d bulk left out), window %d days, %s\n", b.Commits, b.Bulk, b.Window/86400, b.Duration)
	fmt.Fprintf(&sb, "%4s %5s %4s %7s %6s %6s %6s %7s %6s %6s %6s %6s %6s %6s %6s %6s\n", "sup", "conf", "max", "queries", "pred", "prec", "recall", "t.prec", "c.prec", "c.pred", "alarm", "facts", "judged", "follow", "ctrl", "source")
	for _, r := range b.Rows {
		fmt.Fprintf(&sb, "%4d %5.2f %4d %7d %6d %6.3f %6.3f %7.3f %6.3f %6d %6.3f %6d %6d %6.3f %6.3f %6.3f\n",
			r.MinSupport, r.MinConfidence, r.MaxFacts, r.Queries, r.Predictions, r.Precision, r.Recall,
			ratio(r.TestHits, r.TestPredictions), ratio(r.CodeHits, r.CodePredictions), r.CodePredictions,
			r.Alarm, r.Facts, r.Judged, r.FollowRate, r.CtrlRate, ratio(r.Source, r.Judged))
	}
	return sb.String()
}
