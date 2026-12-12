package architecture

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/history"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// Measure is what the code of a project weighs at one moment: the numbers
// the front page of a report judges it on.
type Measure struct {
	Files   int `json:"files"`
	Lines   int `json:"lines"`
	Classes int `json:"classes"`
	Methods int `json:"methods"`
	Tests   int `json:"tests"`
	// Complexity is the cyclomatic complexity of a method, MethodSize its
	// lines, Cohesion the LCOM4 of a class and Maintainability its index,
	// each on average. Isolation scores the tests, from 0 to 100.
	Complexity float64 `json:"complexity"`
	// Cognitive is the cognitive complexity of a method, on average: zero
	// when no language of the project scores it.
	Cognitive float64 `json:"cognitive"`
	// Hard is the share of methods, in percent, whose cognitive complexity
	// is above 15: an average hides them, a share counts them.
	Hard            float64 `json:"hard"`
	MethodSize      float64 `json:"methodSize"`
	Cohesion        float64 `json:"cohesion"`
	Maintainability float64 `json:"maintainability"`
	Isolation       float64 `json:"isolation"`
	// People is the bus factor over the year before, and TopShare the part
	// of the commits its first contributor signs, in percent.
	People   int     `json:"people"`
	TopShare float64 `json:"topShare"`
}

// Moment is a project at one commit: what its code weighs and what its
// architecture holds.
type Moment struct {
	Sha  string `json:"sha"`
	Date string `json:"date"`
	Measure
	// Against counts the imports that run against the layers, Tangled the
	// components caught in cycles.
	Against    int `json:"against"`
	Tangled    int `json:"tangled"`
	Components int `json:"components"`
	// Lead is the commit that changed the most code since the moment
	// before: where to look when a number moved.
	Lead *Lead `json:"lead,omitempty"`
}

// Lead is a commit, and how many lines of source it added and removed.
type Lead struct {
	Sha     string `json:"sha"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// trendVersion changes when what a moment holds does.
const trendVersion = "4"

// trend measures every point of a story but the last, which is the code
// being analyzed: its measure is the caller's. A commit never changes, so
// what was measured at one is kept, under what was measured of it.
func trend(r *repo.Repo, story *history.Story, opts Options) []Moment {
	if opts.Measure == nil || len(story.Points) == 0 {
		return nil
	}
	scope := sha256.Sum256([]byte(trendVersion + "\x00" + codegraph.BuildID() + "\x00" + opts.Scope))
	kept := r.Scratch("trends")
	var moments []Moment
	for i, p := range story.Points {
		moment := Moment{Sha: p.Sha, Date: time.Unix(p.Time, 0).UTC().Format("2006-01-02"), Against: p.Imports, Tangled: p.Tangled, Components: p.Components}
		if i > 0 {
			moment.Lead = lead(r, story.Points[i-1].Sha, p.Sha)
		}
		if i == len(story.Points)-1 {
			moments = append(moments, moment)
			break
		}
		file := ""
		if kept != "" {
			file = filepath.Join(kept, hex.EncodeToString(scope[:6])+"-"+p.Sha+".json")
			if data, err := os.ReadFile(file); err == nil && json.Unmarshal(data, &moment.Measure) == nil {
				moments = append(moments, moment)
				continue
			}
		}
		if opts.Progress != nil {
			fmt.Fprintf(opts.Progress, "\r  measuring the code of %s          ", time.Unix(p.Time, 0).Format("Jan 2006"))
		}
		dir, err := r.Layout(p.Sha, "history-0")
		if err != nil {
			continue
		}
		measure, err := opts.Measure(dir)
		if err != nil {
			continue
		}
		measure.People, measure.TopShare = people(r, p.Sha, p.Time)
		moment.Measure = measure
		if file != "" && os.MkdirAll(kept, 0o755) == nil {
			if data, err := json.Marshal(measure); err == nil {
				_ = os.WriteFile(file, data, 0o644)
			}
		}
		moments = append(moments, moment)
	}
	if opts.Progress != nil {
		fmt.Fprint(opts.Progress, "\r                                              \r")
	}
	return moments
}

// people counts who carried the code over the year before a commit: the
// fewest authors who sign half of the changes to its source files, and the
// share of the first of them.
func people(r *repo.Repo, sha string, when int64) (int, float64) {
	since := time.Unix(when, 0).Add(-Year).Unix()
	out, err := r.Git_("log", sha, fmt.Sprintf("--since=%d", since), "--no-merges", "--name-only", "--format=%x01%an")
	if err != nil {
		return 0, 0
	}
	changes, total := map[string]int{}, 0
	for _, entry := range strings.Split(out, "\x01") {
		author, files, _ := strings.Cut(entry, "\n")
		author = strings.TrimSpace(author)
		if author == "" || author == "noreply@github.com" {
			continue
		}
		for _, name := range strings.Split(files, "\n") {
			if name = strings.TrimSpace(name); name != "" && codegraph.Analyzed(name) {
				changes[author]++
				total++
			}
		}
	}
	if total == 0 {
		return 0, 0
	}
	counts := make([]int, 0, len(changes))
	for _, n := range changes {
		counts = append(counts, n)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(counts)))
	carried, sum := 0, 0
	for _, n := range counts {
		sum += n
		carried++
		if sum >= total/2 {
			break
		}
	}
	return carried, float64(counts[0]) * 100 / float64(total)
}

// lead finds, between two commits, the one that changed the most lines of
// source. Two commits never change, so the answer is kept.
func lead(r *repo.Repo, from, to string) *Lead {
	kept := ""
	if dir := r.Scratch("leads"); dir != "" {
		kept = filepath.Join(dir, from+"-"+to+".json")
		if data, err := os.ReadFile(kept); err == nil {
			found := &Lead{}
			if json.Unmarshal(data, found) == nil {
				if found.Sha == "" {
					return nil
				}
				return found
			}
		}
	}
	args := []string{"log", "--no-merges", "--numstat", "--date=short", "--format=%x01%H%x00%an%x00%ad%x00%s", from + ".." + to, "--"}
	for _, extension := range codegraph.Extensions {
		args = append(args, "*"+extension)
	}
	out, err := r.Git_(args...)
	if err != nil {
		return nil
	}
	best := &Lead{}
	for _, entry := range strings.Split(out, "\x01") {
		head, stats, _ := strings.Cut(entry, "\n")
		fields := strings.Split(head, "\x00")
		if len(fields) < 4 {
			continue
		}
		commit := &Lead{Sha: fields[0], Author: fields[1], Date: fields[2], Subject: fields[3]}
		for _, line := range strings.Split(stats, "\n") {
			var added, removed int
			if n, _ := fmt.Sscanf(line, "%d\t%d\t", &added, &removed); n == 2 {
				commit.Added += added
				commit.Removed += removed
			}
		}
		if commit.Added+commit.Removed > best.Added+best.Removed {
			best = commit
		}
	}
	if kept != "" && os.MkdirAll(filepath.Dir(kept), 0o755) == nil {
		if data, err := json.Marshal(best); err == nil {
			_ = os.WriteFile(kept, data, 0o644)
		}
	}
	if best.Sha == "" {
		return nil
	}
	return best
}
