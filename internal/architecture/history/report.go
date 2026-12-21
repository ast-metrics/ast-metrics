package history

import (
	"fmt"
	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"sort"
	"strings"
	"time"

	"github.com/ast-metrics/ast-metrics/internal/architecture/render"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

func day(t int64) string   { return time.Unix(t, 0).UTC().Format("2006-01-02") }
func month(t int64) string { return time.Unix(t, 0).UTC().Format("Jan 2006") }

func plural(n int) string {
	if n == 1 {
		return "1 import"
	}
	return fmt.Sprintf("%d imports", n)
}

func short(sha string) string {
	if len(sha) > 9 {
		return sha[:9]
	}
	return sha
}

var bars = []rune("▁▂▃▄▅▆▇█")

func spark(values []int) string {
	max := 0
	for _, v := range values {
		if v > max {
			max = v
		}
	}
	var b strings.Builder
	for _, v := range values {
		if max == 0 {
			b.WriteRune(bars[0])
			continue
		}
		b.WriteRune(bars[v*(len(bars)-1)/max])
	}
	return b.String()
}

// Text prints a story for a terminal.
func Text(s *Story, color bool) string {
	dim, red, bold, reset := "", "", "", ""
	if color {
		dim, red, bold, reset = "\x1b[2m", "\x1b[31m", "\x1b[1m", "\x1b[0m"
	}
	var b strings.Builder
	first, last := s.Points[0], s.Points[len(s.Points)-1]
	fmt.Fprintf(&b, "%sFrom %s to %s%s\n\n", bold, month(first.Time), month(last.Time), reset)
	var lines, components, imports []int
	for _, p := range s.Points {
		lines = append(lines, p.Lines)
		components = append(components, p.Components)
		imports = append(imports, p.Imports)
	}
	row := func(label string, values []int, from, to string) {
		fmt.Fprintf(&b, "  %-26s %s  %s%s to %s%s\n", label, spark(values), dim, from, to, reset)
	}
	row("code", lines, render.Size(first.Lines), render.Size(last.Lines))
	row("components on the map", components, fmt.Sprint(first.Components), fmt.Sprint(last.Components))
	row("imports against the layers", imports, fmt.Sprint(first.Imports), fmt.Sprint(last.Imports))

	if len(s.Origins) == 0 {
		fmt.Fprintf(&b, "\nNothing goes against the layers today.\n")
	} else {
		fmt.Fprintf(&b, "\n%sWhere today's dependencies against the layers come from%s\n", bold, reset)
		var older []Origin
		for _, o := range s.Origins {
			arrow := fmt.Sprintf("%s%s -> %s%s", red, o.From, o.To, reset)
			switch {
			case o.Older:
				older = append(older, o)
			case o.Commit.Sha == "":
				fmt.Fprintf(&b, "  %s?%s           %s\n", dim, reset, arrow)
			default:
				fmt.Fprintf(&b, "  %s  %s  %s%s%s\n              %s%s  %s  %s%s\n", day(o.Commit.Time), arrow, dim, plural(o.Imports), reset, dim, short(o.Commit.Sha), o.Author, o.Subject, reset)
			}
		}
		if len(older) > 0 {
			sort.SliceStable(older, func(i, j int) bool { return older[i].Imports > older[j].Imports })
			fmt.Fprintf(&b, "  %solder than %s:%s", dim, month(first.Time), reset)
			for i, o := range older {
				if i == 4 {
					fmt.Fprintf(&b, "%s and %d more%s", dim, len(older)-4, reset)
					break
				}
				if i > 0 {
					b.WriteString(",")
				}
				fmt.Fprintf(&b, " %s -> %s %s(%d)%s", o.From, o.To, dim, o.Imports, reset)
			}
			b.WriteString("\n")
		}
	}
	var fresh []string
	for _, c := range s.Born {
		if !c.Older {
			fresh = append(fresh, fmt.Sprintf("%s %s(%s)%s", c.ID, dim, month(c.Since), reset))
		}
	}
	if len(fresh) > 0 {
		fmt.Fprintf(&b, "\n%sComponents that appeared%s\n  %s\n", bold, reset, strings.Join(fresh, "\n  "))
	}
	return b.String()
}

// HTML writes a story as a page: a slider through the maps, and the
// origin of what goes against the layers.
func HTML(name string, s *Story) string {
	return HTMLForLanguage(name, s, nil)
}

// HTMLForLanguage writes the story page in the language of tr.
func HTMLForLanguage(name string, s *Story, tr *i18n.Translator) string {
	p := render.NewStoryForLanguage(name, date(s.Points[len(s.Points)-1].Time), tr)
	p.Headline, p.Chapters = chapters(s)
	for k, point := range s.Points {
		switch {
		case point.View == nil:
		case k == len(s.Points)-1 && s.Head != nil:
			p.Today(date(point.Time), point.View, s.Head, point.Heirs, point.Gone)
		default:
			p.Moment(date(point.Time), point.View, point.Heirs, point.Gone)
		}
	}
	return p.HTML()
}

// chapters tells the story of an architecture, one chapter per moment
// where something happened to its shape.
func chapters(s *Story) (string, []render.Chapter) {
	last := len(s.Points) - 1
	byMoment := map[int]*render.Chapter{}
	at := func(k int) *render.Chapter {
		if byMoment[k] == nil {
			byMoment[k] = &render.Chapter{Moment: k, When: date(s.Points[k].Time)}
		}
		return byMoment[k]
	}
	short := func(ids []string, max int) string {
		names := make([]string, 0, len(ids))
		for _, id := range ids {
			place := arch.Place(id)
			if place == "" {
				place = "the root"
			}
			names = append(names, place)
		}
		return within(names, max)
	}
	firstKnot := -1
	for k, point := range s.Points {
		if firstKnot < 0 && point.Imports > 0 {
			firstKnot = k
		}
	}
	if view := s.Points[0].View; view != nil && len(view.Nodes) > 0 {
		// The largest first: they are what the reader will look for.
		nodes := append([]arch.Node{}, view.Nodes...)
		sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].Lines > nodes[j].Lines })
		var names []string
		for _, n := range nodes {
			// The files a directory holds beside its subdirectories go
			// by its name.
			if label := strings.TrimSuffix(n.Label, "/*"); label != "." {
				names = append(names, label)
			}
		}
		if len(names) == 0 {
			names = []string{"the files at the root"}
		}
		at(0).Lines = append(at(0).Lines, render.Beat{Kind: "born", Text: "The story is read from here: " + within(names, 6) + "."})
	}
	for _, e := range s.Events {
		size := fmt.Sprintf("%d files", e.Files)
		if e.Files == 1 {
			size = "1 file"
		}
		line := render.Beat{Kind: e.Kind}
		switch e.Kind {
		case Appeared:
			line.Text, line.Note = short(e.To, 6), size
		case Removed:
			line.Text, line.Note = short(e.From, 6)+" removed", size
		case Renamed:
			line.Text, line.Note = short(e.From, 1)+" became "+short(e.To, 1), size
		case Merged:
			line.Text, line.Note = short(e.From, 4)+" merged into "+short(e.To, 1), size
		case Split:
			line.Text, line.Note = short(e.From, 1)+" was split into "+short(e.To, 4), size
		case Extracted:
			line.Text, line.Note = short(e.To, 1)+" was carved out of "+short(e.From, 1), size
		case Moved:
			line.Text, line.Note = fmt.Sprintf("%d components moved from %s to %s", e.Count, short(e.From, 1), short(e.To, 1)), size
		case Untied:
			line.Text = short(e.From, 1) + " no longer imports " + short(e.To, 1)
		}
		at(e.Moment).Lines = append(at(e.Moment).Lines, line)
	}
	moment := func(t int64) int {
		for k, point := range s.Points {
			if point.Time >= t {
				return k
			}
		}
		return last
	}
	origins := append([]Origin(nil), s.Origins...)
	sort.SliceStable(origins, func(i, j int) bool { return origins[i].Commit.Time < origins[j].Commit.Time })
	// Knots tied by one commit from one component are one thing that happened.
	type tie struct {
		moment          int
		from, sha, note string
		to              []string
		imports         int
	}
	var tied []*tie
	for _, o := range origins {
		if o.Older || o.Commit.Sha == "" {
			continue
		}
		var same *tie
		for _, t := range tied {
			if t.from == o.From && t.sha == o.Commit.Sha {
				same = t
			}
		}
		if same == nil {
			same = &tie{moment: moment(o.Commit.Time), from: o.From, sha: o.Commit.Sha, note: fmt.Sprintf("%s · %s · %s", day(o.Commit.Time), o.Author, o.Subject)}
			tied = append(tied, same)
		}
		same.to = append(same.to, o.To)
		same.imports += o.Imports
	}
	for _, t := range tied {
		c := at(t.moment)
		c.Lines = append(c.Lines, render.Beat{Kind: "knot", Text: fmt.Sprintf("%s starts importing %s", short([]string{t.from}, 1), short(t.to, 4)),
			Note: plural(t.imports) + " · " + t.note})
	}
	var out []render.Chapter
	for k := range s.Points {
		if c := byMoment[k]; c != nil {
			out = append(out, *c)
		}
	}
	today := s.Points[last]
	headline := ""
	switch {
	case today.Imports == 0 && firstKnot >= 0:
		headline = "Every dependency points down again."
	case today.Imports == 0:
		headline = fmt.Sprintf("Every dependency has pointed down since %s.", month(s.Points[0].Time))
	case firstKnot > 0:
		// The first knot was tied between two points: the commit of the
		// oldest one that is still there dates it, when it falls in between.
		first := s.Points[firstKnot].Time
		for _, o := range s.Origins {
			if !o.Older && o.Commit.Sha != "" && o.Commit.Time > s.Points[firstKnot-1].Time && o.Commit.Time < first {
				first = o.Commit.Time
			}
		}
		headline = fmt.Sprintf("Clean until %s. %d imports against the layers since.", month(first), today.Imports)
	case s.Points[0].Imports < today.Imports:
		headline = fmt.Sprintf("From %d to %d imports against the layers since %s.", s.Points[0].Imports, today.Imports, month(s.Points[0].Time))
	case s.Points[0].Imports > today.Imports:
		headline = fmt.Sprintf("Getting cleaner: from %d to %d imports against the layers since %s.", s.Points[0].Imports, today.Imports, month(s.Points[0].Time))
	default:
		headline = fmt.Sprintf("%d imports against the layers, as in %s.", today.Imports, month(s.Points[0].Time))
	}
	return headline, out
}

func date(t int64) string { return time.Unix(t, 0).UTC().Format("2 Jan 2006") }

func within(names []string, max int) string {
	if len(names) > max {
		return strings.Join(names[:max], ", ") + fmt.Sprintf(" and %d more", len(names)-max)
	}
	return strings.Join(names, ", ")
}
