package render

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
	"github.com/ast-metrics/ast-metrics/internal/i18n"
)

type pageNode struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Files   int    `json:"files"`
	Lines   int    `json:"lines"`
	Level   int    `json:"level"`
	Open    bool   `json:"open,omitempty"`
	Tangled bool   `json:"tangled,omitempty"`
	// Left counts the files of the component that are out of the picture,
	// and LeftNote says which.
	Left     int    `json:"left,omitempty"`
	LeftNote string `json:"leftNote,omitempty"`
	arch.Portrait
}

type pageLine struct {
	From    int         `json:"from"`
	To      int         `json:"to"`
	Imports int         `json:"imports"`
	Back    bool        `json:"back,omitempty"`
	Samples [][2]string `json:"samples,omitempty"`
}

type pageView struct {
	Title   string      `json:"title"`
	Lead    string      `json:"lead"`
	Insight string      `json:"insight"`
	Meta    string      `json:"meta"`
	Nodes   []pageNode  `json:"nodes"`
	Lines   []pageLine  `json:"lines"`
	Plan    []arch.Step `json:"plan,omitempty"`
	Rules   string      `json:"rules,omitempty"`
	// Hot are the files where frequent change meets complexity.
	Hot []arch.Hot `json:"hot,omitempty"`
	// Copied is the share of the project's code that exists twice, in
	// percent; nil when it was not searched.
	Copied *float64 `json:"copied,omitempty"`
	// Stale lists the paths the instructions for assistants name and that
	// are gone.
	Stale []arch.Stale `json:"stale,omitempty"`
	// Rework is how much of what the last year wrote was rewritten early.
	Rework *arch.Rework `json:"rework,omitempty"`
	// Drift tells the pasted rules the code moved away from.
	Drift []arch.Drift `json:"drift,omitempty"`
	// Smells are the architecture smells found in the view.
	Smells []arch.Smell `json:"smells,omitempty"`
	// Shape is the hidden structure of the project, said on its map.
	Shape *arch.Shape `json:"shape,omitempty"`
}

// Chapter is what happened to a project on the way to one of its moments.
type Chapter struct {
	// Moment is the index of the moment the chapter leads to.
	Moment int    `json:"moment"`
	When   string `json:"when"`
	Lines  []Beat `json:"lines"`
}

// Beat is one thing that happened: its kind (born, removed, renamed,
// merged, split, extracted, moved, untied or knot), said in a few words,
// and a note for who wants the detail.
type Beat struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Note string `json:"note,omitempty"`
}

// Page is a report one can walk through: the map of the project, and the
// inside of every component that has one.
type Page struct {
	Name string
	Note string
	Left string
	// Extra is HTML set under the map.
	Extra string
	// Headline and Chapters tell a story page.
	Headline string
	Chapters []Chapter
	timeline []moment
	views    map[string]pageView
	home     string
	// Translator renders the static chrome and generated prose; nil is English.
	Translator *i18n.Translator
}

type moment struct {
	Date    string         `json:"date"`
	ID      string         `json:"id"`
	Imports int            `json:"imports"`
	Heirs   map[string]int `json:"heirs,omitempty"`
	Gone    int            `json:"gone,omitempty"`
}

// NewStory starts a page that walks through moments of a project.
func NewStory(name, note string) *Page { return NewStoryForLanguage(name, note, nil) }

// NewStoryForLanguage starts a story page in the language of tr.
func NewStoryForLanguage(name, note string, tr *i18n.Translator) *Page {
	return &Page{Name: name, Note: note, views: map[string]pageView{}, Translator: tr}
}

// Moment adds the map of a project at a date; the last one added is the
// one the page opens on.
func (p *Page) Moment(date string, v *arch.View, heirs map[string]int, gone int) {
	id := fmt.Sprintf("@%d", len(p.timeline))
	imports := p.add(id, date, p.Name, v, nil, nil)
	p.timeline = append(p.timeline, moment{Date: date, ID: id, Imports: imports, Heirs: heirs, Gone: gone})
	p.home = id
}

// add draws a view and returns the imports that run against its layers.
func (p *Page) add(id, title, subject string, v *arch.View, open map[string]bool, m *arch.Model) int {
	l := v.Layers()
	portraits := v.Portraits(l)
	pv := pageView{Title: title}
	pv.Lead, pv.Insight, pv.Meta = story(subject, v, l, portraits)
	pv.Hot = v.Hotspots(6)
	pv.Smells = v.Smells(l)
	// The cost of a change is a fact of the whole project: it is said on
	// its map, not inside every directory.
	if cost := -1.0; m != nil && id == p.home {
		pv.Shape = v.Shape()
		pv.Stale = m.Stale
		pv.Rework = m.Rework
		pv.Drift = m.Drift
		if share := m.Copied(); share >= 0 {
			pv.Copied = &share
		}
		if cost = m.Propagation(); cost >= 0 {
			pv.Meta += fmt.Sprintf(" · a change reaches %s of the files", percent(cost))
		}
	}
	if p.Translator != nil && p.Translator.Language() != i18n.DefaultLanguage {
		pv.Lead, pv.Insight, pv.Meta = localizeArchitectureStory(p.Translator, pv.Lead, pv.Insight, pv.Meta)
		if pv.Title == "Map" {
			pv.Title = "架构图"
		}
	}
	tangled := map[int]bool{}
	for _, t := range l.Tangles {
		for _, i := range t {
			tangled[i] = true
		}
	}
	for i, n := range v.Nodes {
		node := pageNode{ID: n.ID, Label: n.Label, Files: n.Files, Lines: n.Lines, Level: l.Level[i], Open: open[n.ID], Tangled: tangled[i], Portrait: portraits[i]}
		if m != nil && arch.Place(n.ID) == n.ID {
			generated, data, tests := m.Left(n.ID)
			var parts []string
			for _, part := range []struct {
				count int
				what  string
			}{{generated, "generated, vendored, build or migration"}, {data, "data or template"}, {tests, "test"}} {
				if part.count > 0 {
					parts = append(parts, fmt.Sprintf("%s %s", thousands(part.count), part.what))
				}
			}
			if node.Left = generated + data + tests; node.Left > 0 {
				word := " files"
				if node.Left == 1 {
					word = " file"
				}
				node.LeftNote = strings.Join(parts, ", ") + word + " left out of the picture"
			}
		}
		pv.Nodes = append(pv.Nodes, node)
	}
	against := 0
	for i, e := range v.Edges {
		pv.Lines = append(pv.Lines, pageLine{From: e.From, To: e.To, Imports: e.Imports, Back: l.Back[i], Samples: e.Samples})
		if l.Back[i] {
			against += e.Imports
		}
	}
	if against > 0 {
		pv.Plan = v.Plan(l)
	}
	if open != nil && id == p.home || open == nil {
		pv.Rules = Rules(v, l)
	}
	p.views[id] = pv
	return against
}

// viewLimit caps the number of components a page can be walked into.
const viewLimit = 400

// leftOut says what a model left out of the picture.
func leftOut(m *arch.Model) string {
	var left []string
	for _, skipped := range []struct {
		count int
		what  string
	}{{m.Tests, "test and example"}, {m.Generated, "generated, vendored or build"}, {m.Data, "data or template"}} {
		if skipped.count > 0 {
			left = append(left, fmt.Sprintf("%s %s", thousands(skipped.count), skipped.what))
		}
	}
	if len(left) == 0 {
		return ""
	}
	return " Left out: " + strings.Join(left, ", ") + " files."
}

// walkable lists the directories of a model one can walk into, the
// largest first.
func walkable(m *arch.Model) ([]string, map[string]bool) {
	var dirs []string
	var walk func(dir string)
	walk = func(dir string) {
		parts := m.Parts(dir)
		if len(parts) >= 2 {
			dirs = append(dirs, dir)
		}
		for _, part := range parts {
			if m.Has(part) && !strings.HasSuffix(part, "/"+arch.Own) && part != arch.Own {
				walk(part)
			}
		}
	}
	walk(m.Root())
	sort.SliceStable(dirs, func(i, j int) bool { return m.Lines(dirs[i]) > m.Lines(dirs[j]) })
	if len(dirs) > viewLimit {
		dirs = dirs[:viewLimit]
	}
	open := map[string]bool{}
	for _, dir := range dirs {
		open[dir] = true
	}
	return dirs, open
}

func (p *Page) inside(m *arch.Model, dirs []string, open map[string]bool) {
	for _, dir := range dirs {
		title := dir
		if dir == "" {
			title = "(root)"
			if p.Translator != nil && p.Translator.Language() == i18n.ChineseLanguage {
				title = "（根目录）"
			}
		}
		p.add(dir, title, title, m.Inside(dir), open, m)
	}
}

// NewPage draws the map of a model and the inside of its directories.
func NewPage(name, note string, m *arch.Model, budget int) *Page {
	return NewPageForLanguage(name, note, m, budget, nil)
}

// NewPageForLanguage draws the page in the language of tr.
func NewPageForLanguage(name, note string, m *arch.Model, budget int, tr *i18n.Translator) *Page {
	p := &Page{Name: name, Note: note, Left: leftOut(m), views: map[string]pageView{}, home: "@map", Translator: tr}
	dirs, open := walkable(m)
	p.add(p.home, "Map", name, m.Map("", budget), open, m)
	p.inside(m, dirs, open)
	return p
}

// Today adds the last moment of a story: the map of the project as it is,
// which one can walk into like the map of a page.
func (p *Page) Today(date string, v *arch.View, m *arch.Model, heirs map[string]int, gone int) {
	id := fmt.Sprintf("@%d", len(p.timeline))
	p.home, p.Left = id, leftOut(m)
	dirs, open := walkable(m)
	imports := p.add(id, date, p.Name, v, open, m)
	p.timeline = append(p.timeline, moment{Date: date, ID: id, Imports: imports, Heirs: heirs, Gone: gone})
	p.inside(m, dirs, open)
}

// story says a view in three breaths: a verdict, the one thing worth
// knowing next, and its size.
func story(subject string, v *arch.View, l *arch.Layers, portraits []arch.Portrait) (lead, insight, meta string) {
	lines, linked := 0, map[int]bool{}
	for _, n := range v.Nodes {
		lines += n.Lines
	}
	for _, e := range v.Edges {
		linked[e.From], linked[e.To] = true, true
	}
	bedrock, biggest := -1, -1
	for i, p := range portraits {
		if bedrock < 0 || p.Rest > portraits[bedrock].Rest {
			bedrock = i
		}
		if biggest < 0 || v.Nodes[i].Lines > v.Nodes[biggest].Lines {
			biggest = i
		}
	}
	rests := ""
	if others := len(linked) - 1; bedrock >= 0 && others >= 2 {
		switch rest := portraits[bedrock].Rest; {
		case rest == others:
			rests = fmt.Sprintf("Everything rests on %s.", v.Nodes[bedrock].Label)
		case 2*rest >= others:
			rests = fmt.Sprintf("%d of the %d others rest on %s.", rest, others, v.Nodes[bedrock].Label)
		}
	}
	if rests == "" && biggest >= 0 && lines > 0 && len(v.Nodes) > 2 && v.Nodes[biggest].Lines*100/lines >= 35 {
		rests = fmt.Sprintf("%s alone holds %d%% of the code.", v.Nodes[biggest].Label, v.Nodes[biggest].Lines*100/lines)
	}
	meta = fmt.Sprintf("%s · %s", Size(lines), plural(len(v.Nodes), "component", "components"))
	back := Against(v, l)
	switch {
	case len(v.Edges) == 0:
		return "Nothing here imports anything else here.", "", meta
	case len(back) == 0:
		return "Every dependency points down.", rests, meta + " · no cycle"
	}
	imports, tangled := 0, 0
	for _, e := range back {
		imports += e.Imports
	}
	for _, t := range l.Tangles {
		tangled += len(t)
	}
	meta += fmt.Sprintf(" · %d caught in cycles · %s to move", tangled, strings.Replace(plural(imports, "import", "imports"), fmt.Sprint(imports), thousands(imports), 1))
	leaving, worst := map[int]int{}, back[0].From
	for _, e := range back {
		leaving[e.From]++
		if leaving[e.From] > leaving[worst] {
			worst = e.From
		}
	}
	switch {
	case len(back) == 1:
		insight = fmt.Sprintf("%s imports %s, which is built on it.", v.Nodes[back[0].From].Label, v.Nodes[back[0].To].Label)
	case len(back) >= 4 && 5*leaving[worst] >= 2*len(back):
		insight = fmt.Sprintf("%d of them start in %s.", leaving[worst], v.Nodes[worst].Label)
	default:
		insight = fmt.Sprintf("The heaviest is %s → %s.", v.Nodes[back[0].From].Label, v.Nodes[back[0].To].Label)
	}
	return fmt.Sprintf("%s against the layers.", plural(len(back), "dependency runs", "dependencies run")), insight, meta
}

// Verdict says a view the way the page opens: the sentence, the one thing
// worth knowing next, and its size.
func Verdict(v *arch.View, l *arch.Layers) (lead, insight, meta string) {
	return VerdictForLanguage(v, l, nil)
}

// VerdictForLanguage is Verdict in the language of tr.
func VerdictForLanguage(v *arch.View, l *arch.Layers, tr *i18n.Translator) (lead, insight, meta string) {
	lead, insight, meta = story("", v, l, v.Portraits(l))
	if tr == nil || tr.Language() == i18n.DefaultLanguage {
		return
	}
	lead, insight, meta = localizeArchitectureStory(tr, lead, insight, meta)
	return
}

// HTML writes the page as one file that needs nothing else.
func (p *Page) HTML() string {
	data, _ := json.Marshal(map[string]any{"views": p.views, "home": p.home, "name": p.Name, "timeline": p.timeline, "chapters": p.Chapters, "headline": p.Headline})
	out := strings.ReplaceAll(pageTemplate, "{{name}}", html.EscapeString(p.Name))
	out = strings.ReplaceAll(out, "{{note}}", html.EscapeString(p.Note))
	out = strings.ReplaceAll(out, "{{left}}", html.EscapeString(p.Left))
	out = strings.ReplaceAll(out, "{{extra}}", p.Extra)
	out = strings.ReplaceAll(out, "{{data}}", strings.ReplaceAll(string(data), "</", `<\/`))
	if p.Translator != nil && p.Translator.Language() != i18n.DefaultLanguage {
		out = localizeArchitectureHTML(p.Translator, out)
	}
	return out
}

//go:embed page.html
var pageTemplate string

// thousands writes a count with a comma every three digits.
func thousands(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// percent writes a share, with a decimal under ten.
func percent(share float64) string {
	if share < 10 {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", share), ".0") + "%"
	}
	return fmt.Sprintf("%.0f%%", share)
}
