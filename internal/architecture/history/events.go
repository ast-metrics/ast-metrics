package history

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/codegraph"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
)

// The kinds of things that happen to the shape of a project.
const (
	Appeared  = "born"      // a component appears
	Removed   = "removed"   // a component is deleted
	Renamed   = "renamed"   // a component moves to a place that did not exist
	Merged    = "merged"    // a component moves into one that existed
	Split     = "split"     // a component is shared out between several
	Extracted = "extracted" // a new component is carved out of one that stays
	Untied    = "untied"    // a dependency against the layers is gone
	Moved     = "moved"     // several components move together from one place to another
)

// Event is something that happened to the shape of a project between two
// points of its story.
type Event struct {
	// Moment is the index of the point the event leads to.
	Moment int
	Kind   string
	// From and To name components: what was there, and what came of it.
	From, To []string
	// Count tells how many components a move carried.
	Count int
	Files int
	Lines int
}

// small is the size under which a component coming or going is not told.
const smallFiles, smallLines = 2, 400

func related(a, b string) bool {
	a, b = arch.Place(a), arch.Place(b)
	return a == b || a == "" || b == "" || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// renames lists the source files git sees as moved between two commits.
// Git compares every file that went with every file that came: asked about
// sources only, it leaves alone the assets that are most of a repository,
// and that no component is made of. Two commits never change, so the answer
// is kept.
func renames(r *repo.Repo, a, b string) map[string]string {
	moved := map[string]string{}
	kept := ""
	if dir := r.Scratch("renames"); dir != "" {
		kept = filepath.Join(dir, a+"-"+b+".json")
		if data, err := os.ReadFile(kept); err == nil && json.Unmarshal(data, &moved) == nil {
			return moved
		}
	}
	args := []string{"diff", "-M60%", "--name-status", "--diff-filter=R", "-z", a, b, "--"}
	for _, extension := range codegraph.Extensions {
		args = append(args, "*"+extension)
	}
	out, err := r.Git_(args...)
	if err != nil {
		return nil
	}
	fields := strings.Split(out, "\x00")
	for i := 0; i+2 < len(fields); i += 3 {
		moved[fields[i+1]] = fields[i+2]
	}
	if kept != "" && os.MkdirAll(filepath.Dir(kept), 0o755) == nil {
		if data, err := json.Marshal(moved); err == nil {
			_ = os.WriteFile(kept, data, 0o644)
		}
	}
	return moved
}

// between tells what happened to the components of a project from one
// model to the next. Only files that moved count as a move: a directory
// the map shows whole at one date and opened at the next has not changed.
func between(moment int, before, after *arch.Model, budget int, moved map[string]string) []Event {
	was, is := before.Map("", budget), after.Map("", budget)
	flows := map[string]map[string]int{}
	arrived := map[string]int{}
	for old, now := range moved {
		a, b := was.OwnerOf(old), is.OwnerOf(now)
		if a == "" || b == "" || related(a, b) {
			continue
		}
		if flows[a] == nil {
			flows[a] = map[string]int{}
		}
		lines := before.LinesOf(old)
		flows[a][b] += lines
		arrived[b] += lines
	}
	var events []Event
	explained := map[string]bool{}
	for _, n := range was.Nodes {
		type target struct {
			id    string
			lines int
		}
		var targets []target
		for id, lines := range flows[n.ID] {
			if 5*lines >= n.Lines {
				targets = append(targets, target{id, lines})
			}
		}
		sort.Slice(targets, func(i, j int) bool {
			if targets[i].lines != targets[j].lines {
				return targets[i].lines > targets[j].lines
			}
			return targets[i].id < targets[j].id
		})
		gone := !after.Has(arch.Place(n.ID))
		switch {
		case gone && len(targets) >= 2:
			e := Event{Moment: moment, Kind: Split, From: []string{n.ID}, Files: n.Files, Lines: n.Lines}
			for _, t := range targets {
				e.To = append(e.To, t.id)
				explained[t.id] = true
			}
			events = append(events, e)
		case gone && len(targets) == 1:
			kind := Renamed
			if before.Has(arch.Place(targets[0].id)) {
				kind = Merged
			}
			events = append(events, Event{Moment: moment, Kind: kind, From: []string{n.ID}, To: []string{targets[0].id}, Files: n.Files, Lines: n.Lines})
			explained[targets[0].id] = true
		case gone:
			if n.Files > smallFiles || n.Lines > smallLines {
				events = append(events, Event{Moment: moment, Kind: Removed, From: []string{n.ID}, Files: n.Files, Lines: n.Lines})
			}
		default:
			for _, t := range targets {
				if !before.Has(arch.Place(t.id)) && 2*arrived[t.id] >= after.Lines(arch.Place(t.id)) {
					events = append(events, Event{Moment: moment, Kind: Extracted, From: []string{n.ID}, To: []string{t.id}, Files: after.Count(arch.Place(t.id)), Lines: after.Lines(arch.Place(t.id))})
					explained[t.id] = true
				}
			}
		}
	}
	var born Event
	for _, n := range is.Nodes {
		if explained[n.ID] || before.Has(arch.Place(n.ID)) || n.Files <= smallFiles && n.Lines <= smallLines {
			continue
		}
		// A place that held nothing and is mostly made of files that came
		// from elsewhere was told above, or is too mixed to tell.
		if 2*arrived[n.ID] >= n.Lines {
			continue
		}
		born.To = append(born.To, n.ID)
		born.Files += n.Files
		born.Lines += n.Lines
	}
	if len(born.To) > 0 {
		born.Moment, born.Kind = moment, Appeared
		events = append(events, born)
	}
	return events
}

func parentOf(id string) string {
	place := arch.Place(id)
	if i := strings.LastIndex(place, "/"); i >= 0 {
		return place[:i]
	}
	return ""
}

// condense tells the events of one moment as a reader would: components
// that went to the same place merged, those that left one place for
// another together moved, and what was deleted is one line.
func condense(events []Event) []Event {
	var out []Event
	// Several components into one.
	into := map[string][]int{}
	for i, e := range events {
		if e.Kind == Renamed || e.Kind == Merged {
			into[e.To[0]] = append(into[e.To[0]], i)
		}
	}
	used := map[int]bool{}
	var targets []string
	for target, sources := range into {
		if len(sources) >= 2 {
			targets = append(targets, target)
		}
	}
	sort.Strings(targets)
	for _, target := range targets {
		merged := Event{Moment: events[into[target][0]].Moment, Kind: Merged, To: []string{target}}
		for _, i := range into[target] {
			used[i] = true
			merged.From = append(merged.From, events[i].From[0])
			merged.Files += events[i].Files
			merged.Lines += events[i].Lines
		}
		out = append(out, merged)
	}
	// Several components from one place to another.
	type way struct{ from, to string }
	along := map[way][]int{}
	var ways []way
	for i, e := range events {
		if used[i] || e.Kind != Renamed && e.Kind != Merged {
			continue
		}
		w := way{parentOf(e.From[0]), parentOf(e.To[0])}
		if along[w] == nil {
			ways = append(ways, w)
		}
		along[w] = append(along[w], i)
	}
	for _, w := range ways {
		if len(along[w]) < 3 || w.from == w.to {
			continue
		}
		moved := Event{Moment: events[along[w][0]].Moment, Kind: Moved, From: []string{w.from}, To: []string{w.to}, Count: len(along[w])}
		for _, i := range along[w] {
			used[i] = true
			moved.Files += events[i].Files
			moved.Lines += events[i].Lines
		}
		out = append(out, moved)
	}
	removed := Event{Kind: Removed}
	for i, e := range events {
		switch {
		case used[i]:
		case e.Kind == Removed:
			removed.Moment = e.Moment
			removed.From = append(removed.From, e.From...)
			removed.Files += e.Files
			removed.Lines += e.Lines
		default:
			out = append(out, e)
		}
	}
	if len(removed.From) > 0 {
		out = append(out, removed)
	}
	rank := map[string]int{Moved: 0, Renamed: 1, Merged: 2, Split: 3, Extracted: 4, Appeared: 5, Removed: 6, Untied: 7}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Kind] < rank[out[j].Kind] })
	return out
}
