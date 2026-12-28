// Package render draws views: as SVG, as Mermaid, as text.
package render

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"

	"github.com/ast-metrics/ast-metrics/internal/architecture/arch"
)

// Marks tell what a change did to a box or a line.
const (
	MarkNew   = "new"
	MarkCycle = "cycle"
	MarkGone  = "gone"
)

// Box is a component placed on the page.
type Box struct {
	ID, Label  string
	Files      int
	Lines      int
	X, Y, W, H float64
	Level      int
	Tangled    bool
	Open       bool
	Group      int
	Mark       string
}

// Line is a dependency drawn between two boxes.
type Line struct {
	From, To int
	Imports  int
	Back     bool
	// Implied tells that the dependency also exists through others: the
	// picture would say the same without it, so it is drawn lightly.
	Implied bool
	Mark    string
	Path    string
	Samples [][2]string
}

// Diagram is a view laid out.
type Diagram struct {
	Dir   string
	W, H  float64
	Boxes []Box
	Lines []Line
}

const (
	boxH     = 46.0
	gapX     = 22.0
	gapY     = 58.0
	wrapGapY = 14.0
	maxRow   = 1240.0
	margin   = 28.0
	charW    = 7.25
)

// Layout places the components of a view in rows, one row per level, what
// depends above what is depended on. Inside a row the boxes are ordered to
// keep the lines short.
func Layout(v *arch.View, l *arch.Layers) *Diagram {
	d := &Diagram{Dir: v.Dir}
	n := len(v.Nodes)
	tangled := make([]bool, n)
	for _, t := range l.Tangles {
		for _, i := range t {
			tangled[i] = true
		}
	}
	groups := map[string]int{}
	for i, node := range v.Nodes {
		head := node.Label
		if j := strings.IndexByte(head, '/'); j >= 0 {
			head = head[:j]
		} else {
			head = ""
		}
		g, ok := groups[head]
		if !ok {
			g = len(groups)
			groups[head] = g
		}
		w := math.Max(96, float64(len([]rune(node.Label)))*charW+30)
		d.Boxes = append(d.Boxes, Box{
			ID: node.ID, Label: node.Label, Files: node.Files, Lines: node.Lines,
			W: w, H: boxH, Level: l.Level[i], Tangled: tangled[i], Open: node.Parts > 0, Group: g,
		})
	}
	if len(groups) < 2 {
		for i := range d.Boxes {
			d.Boxes[i].Group = -1
		}
	}

	neighbours := make([][]int, n)
	for _, e := range v.Edges {
		neighbours[e.From] = append(neighbours[e.From], e.To)
		neighbours[e.To] = append(neighbours[e.To], e.From)
	}
	rows := make([][]int, l.Height)
	for i := range d.Boxes {
		rows[d.Boxes[i].Level] = append(rows[d.Boxes[i].Level], i)
	}
	for _, row := range rows {
		sort.Slice(row, func(a, b int) bool { return d.Boxes[row[a]].Label < d.Boxes[row[b]].Label })
	}
	// A box is drawn towards the middle of what it is tied to. A few passes
	// are enough for the order to settle.
	position := make([]float64, n)
	place := func() {
		for _, row := range rows {
			for k, i := range row {
				position[i] = (float64(k) + 0.5) / float64(len(row))
			}
		}
	}
	place()
	for pass := 0; pass < 8; pass++ {
		for r := range rows {
			row := rows[r]
			if pass%2 == 1 {
				row = rows[len(rows)-1-r]
			}
			want := map[int]float64{}
			for _, i := range row {
				if len(neighbours[i]) == 0 {
					want[i] = position[i]
					continue
				}
				sum := 0.0
				for _, j := range neighbours[i] {
					sum += position[j]
				}
				want[i] = sum / float64(len(neighbours[i]))
			}
			sort.SliceStable(row, func(a, b int) bool {
				if want[row[a]] != want[row[b]] {
					return want[row[a]] < want[row[b]]
				}
				return d.Boxes[row[a]].Label < d.Boxes[row[b]].Label
			})
			for k, i := range row {
				position[i] = (float64(k) + 0.5) / float64(len(row))
			}
		}
	}

	// Rows are drawn from the top level down; a row too wide for the page
	// is folded into several lines.
	type line struct {
		boxes []int
		width float64
	}
	var lines []line
	var folded []bool
	for r := len(rows) - 1; r >= 0; r-- {
		total := 0.0
		for _, i := range rows[r] {
			total += d.Boxes[i].W + gapX
		}
		parts := int(math.Ceil(total / maxRow))
		if parts < 1 {
			parts = 1
		}
		target := total / float64(parts)
		current := line{}
		first := true
		for _, i := range rows[r] {
			if current.width > 0 && current.width+d.Boxes[i].W > target+60 {
				lines = append(lines, current)
				folded = append(folded, !first)
				first = false
				current = line{}
			}
			current.boxes = append(current.boxes, i)
			current.width += d.Boxes[i].W + gapX
		}
		if len(current.boxes) > 0 {
			lines = append(lines, current)
			folded = append(folded, !first)
		}
	}
	widest := 0.0
	for _, ln := range lines {
		if ln.width-gapX > widest {
			widest = ln.width - gapX
		}
	}
	side := 0.0
	if len(l.Back) > 0 {
		side = 70
	}
	d.W = widest + 2*margin + side
	y := margin
	for k, ln := range lines {
		if k > 0 {
			if folded[k] {
				y += wrapGapY
			} else {
				y += gapY
			}
		}
		x := margin + (widest-(ln.width-gapX))/2
		for _, i := range ln.boxes {
			d.Boxes[i].X, d.Boxes[i].Y = x, y
			x += d.Boxes[i].W + gapX
		}
		y += boxH
	}
	d.H = y + margin

	// Each line leaves and reaches a box at a point of its own, so that
	// lines to the left go left.
	type end struct {
		line  int
		other float64
	}
	down := make([][]end, n)
	up := make([][]end, n)
	for i, e := range v.Edges {
		back := l.Back[i]
		d.Lines = append(d.Lines, Line{From: e.From, To: e.To, Imports: e.Imports, Back: back, Samples: e.Samples})
		if back {
			continue
		}
		down[e.From] = append(down[e.From], end{i, d.Boxes[e.To].X + d.Boxes[e.To].W/2})
		up[e.To] = append(up[e.To], end{i, d.Boxes[e.From].X + d.Boxes[e.From].W/2})
	}
	// reach[a] holds what a depends on through at least one other component.
	kept := make([][]int, n)
	for i, e := range v.Edges {
		if !l.Back[i] {
			kept[e.From] = append(kept[e.From], e.To)
		}
	}
	all := make([]map[int]bool, n)
	var closure func(int) map[int]bool
	closure = func(a int) map[int]bool {
		if all[a] != nil {
			return all[a]
		}
		all[a] = map[int]bool{}
		for _, b := range kept[a] {
			all[a][b] = true
			for c := range closure(b) {
				all[a][c] = true
			}
		}
		return all[a]
	}
	for i, e := range v.Edges {
		if l.Back[i] {
			continue
		}
		for _, b := range kept[e.From] {
			if b != e.To && closure(b)[e.To] {
				d.Lines[i].Implied = true
				break
			}
		}
	}
	port := func(box Box, ends []end, line int) float64 {
		sort.SliceStable(ends, func(a, b int) bool { return ends[a].other < ends[b].other })
		for k, e := range ends {
			if e.line == line {
				span := box.W * 0.62
				return box.X + box.W/2 - span/2 + span*(float64(k)+0.5)/float64(len(ends))
			}
		}
		return box.X + box.W/2
	}
	for i := range d.Lines {
		ln := &d.Lines[i]
		a, b := d.Boxes[ln.From], d.Boxes[ln.To]
		if ln.Back {
			// Against the layers: around the right side, from the lower box
			// up to the higher one.
			if math.Abs(a.Y-b.Y) < 1 {
				x1, x2 := a.X+a.W/2, b.X+b.W/2
				rise := 16 + math.Min(26, math.Abs(x1-x2)/10)
				ln.Path = fmt.Sprintf("M%.1f %.1f C%.1f %.1f %.1f %.1f %.1f %.1f", x1, a.Y, x1, a.Y-rise, x2, b.Y-rise, x2, b.Y-4)
				continue
			}
			x1, y1 := a.X+a.W, a.Y+a.H/2
			x2, y2 := b.X+b.W, b.Y+b.H/2
			bulge := 34 + math.Min(60, math.Abs(y1-y2)/6)
			reach := math.Max(x1, x2) + bulge
			ln.Path = fmt.Sprintf("M%.1f %.1f C%.1f %.1f %.1f %.1f %.1f %.1f", x1, y1, reach, y1, reach, y2, x2+5, y2)
			continue
		}
		x1, y1 := port(a, down[ln.From], i), a.Y+a.H
		x2, y2 := port(b, up[ln.To], i), b.Y-4
		bend := math.Max(18, (y2-y1)*0.45)
		ln.Path = fmt.Sprintf("M%.1f %.1f C%.1f %.1f %.1f %.1f %.1f %.1f", x1, y1, x1, y1+bend, x2, y2-bend, x2, y2)
	}
	return d
}

// Size formats a count of lines.
func Size(lines int) string {
	switch {
	case lines >= 1000000:
		return fmt.Sprintf("%.1fM lines", float64(lines)/1e6)
	case lines >= 10000:
		return fmt.Sprintf("%dk lines", lines/1000)
	case lines >= 1000:
		return fmt.Sprintf("%.1fk lines", float64(lines)/1000)
	}
	return fmt.Sprintf("%d lines", lines)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Style is the stylesheet of a diagram, light and dark.
const Style = `
.archi{--paper:#fbfaf7;--card:#fff;--ink:#1d2129;--soft:#6b7280;--rule:#d9d5cc;--line:#7c8594;--red:#cf2e2e;--green:#1a7f4b;--tint:#f1eee7;font-family:ui-monospace,"SF Mono","JetBrains Mono",Menlo,Consolas,monospace}
@media (prefers-color-scheme:dark){.archi{--paper:#15171c;--card:#1e2128;--ink:#e8eaee;--soft:#9aa1ad;--rule:#353a45;--line:#8d95a3;--red:#ff6b6b;--green:#4cc38a;--tint:#262a33}}
.archi .box rect.body{fill:var(--card);stroke:var(--rule);stroke-width:1}
.archi .box.open{cursor:pointer}
.archi .box.open:hover rect.body{stroke:var(--ink)}
.archi .box text.name{fill:var(--ink);font-size:12.5px;font-weight:600}
.archi .box text.meta{fill:var(--soft);font-size:10.5px}
.archi .box.tangled rect.body{stroke:var(--red);stroke-dasharray:4 3}
.archi .box.new rect.body{stroke:var(--green);stroke-width:2}
.archi .box.gone rect.body{stroke-dasharray:3 3;opacity:.55}
.archi .box.gone text{opacity:.55;text-decoration:line-through}
.archi .dep{fill:none;stroke:var(--line);opacity:.42}
.archi .dep.implied{opacity:.13}
.archi .dep.back{stroke:var(--red);opacity:.6;stroke-dasharray:5 4}
.archi .dep.new{stroke:var(--green);opacity:1}
.archi .dep.cycle{stroke:var(--red);opacity:1}
.archi .dep.gone{stroke-dasharray:2 5;opacity:.5}
.archi .hit{fill:none;stroke:transparent;stroke-width:12;cursor:pointer}
.archi .head{fill:var(--line)}
.archi .head.back,.archi .head.cycle{fill:var(--red)}
.archi .head.new{fill:var(--green)}
.archi.focus .box,.archi.focus .dep{opacity:.12;transition:opacity .12s}
.archi.focus .box.lit{opacity:1}
.archi.focus .dep.lit{opacity:.95}
.archi .g0{fill:#4f7cac}.archi .g1{fill:#c2703d}.archi .g2{fill:#5a9367}.archi .g3{fill:#9a6fb0}.archi .g4{fill:#c9a227}.archi .g5{fill:#3d9c9c}.archi .g6{fill:#b85c7a}.archi .g7{fill:#7a8450}
`

// SVG draws the diagram. Standalone adds the stylesheet, for a file that
// is opened by itself.
func (d *Diagram) SVG(standalone bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" class="archi" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img">`, d.W, d.H, d.W, d.H)
	if standalone {
		fmt.Fprintf(&b, "<title>Architecture dependency map</title><style>%s</style><rect width=\"100%%\" height=\"100%%\" fill=\"var(--paper)\"/>", Style)
	}
	b.WriteString(`<defs>`)
	for _, kind := range []string{"", "back", "new", "cycle"} {
		fmt.Fprintf(&b, `<marker id="a%s" viewBox="0 0 8 8" refX="7" refY="4" markerUnits="userSpaceOnUse" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path class="head %s" d="M0 0L8 4L0 8z"/></marker>`, kind, kind)
	}
	b.WriteString(`</defs><g class="deps">`)
	order := make([]int, len(d.Lines))
	for i := range order {
		order[i] = i
	}
	// Marked lines are drawn last, above the others.
	sort.SliceStable(order, func(a, b int) bool { return weight(d.Lines[order[a]]) < weight(d.Lines[order[b]]) })
	for _, i := range order {
		ln := d.Lines[i]
		class, marker := "dep", "a"
		switch {
		case ln.Mark == MarkCycle:
			class, marker = "dep cycle", "acycle"
		case ln.Mark == MarkNew:
			class, marker = "dep new", "anew"
		case ln.Mark == MarkGone:
			class = "dep gone"
		case ln.Back:
			class, marker = "dep back", "aback"
		case ln.Implied:
			class = "dep implied"
		}
		width := 1 + math.Min(2.6, math.Log2(float64(ln.Imports)+1)*0.4)
		if ln.Implied {
			width = 1
		}
		if ln.Mark == MarkNew || ln.Mark == MarkCycle {
			width += 1
		}
		title := fmt.Sprintf("%s → %s · %s", d.Boxes[ln.From].Label, d.Boxes[ln.To].Label, plural(ln.Imports, "import", "imports"))
		fmt.Fprintf(&b, `<path class="%s" data-i="%d" data-from="%d" data-to="%d" d="%s" stroke-width="%.1f" marker-end="url(#%s)"><title>%s</title></path>`,
			class, i, ln.From, ln.To, ln.Path, width, marker, html.EscapeString(title))
		fmt.Fprintf(&b, `<path class="hit" data-i="%d" d="%s"><title>%s</title></path>`, i, ln.Path, html.EscapeString(title))
	}
	b.WriteString(`</g><g class="boxes">`)
	for i, box := range d.Boxes {
		class := "box"
		if box.Open {
			class += " open"
		}
		if box.Tangled {
			class += " tangled"
		}
		if box.Mark != "" {
			class += " " + box.Mark
		}
		fmt.Fprintf(&b, `<g class="%s" data-n="%d" data-id="%s" transform="translate(%.1f %.1f)">`, class, i, html.EscapeString(box.ID), box.X, box.Y)
		fmt.Fprintf(&b, `<rect class="body" width="%.1f" height="%.0f" rx="7"/>`, box.W, box.H)
		if box.Group >= 0 {
			fmt.Fprintf(&b, `<rect class="g%d" x="0.5" y="8" width="3.5" height="%.0f" rx="1.5"/>`, box.Group%8, box.H-16)
		}
		fmt.Fprintf(&b, `<text class="name" x="14" y="20">%s</text>`, html.EscapeString(box.Label))
		meta := plural(box.Files, "file", "files") + " · " + Size(box.Lines)
		if box.Files == 1 && !box.Open {
			meta = Size(box.Lines)
		}
		if float64(len(meta))*6.3+28 > box.W {
			meta = plural(box.Files, "file", "files")
		}
		fmt.Fprintf(&b, `<text class="meta" x="14" y="36">%s</text>`, meta)
		b.WriteString(`</g>`)
	}
	b.WriteString(`</g></svg>`)
	return b.String()
}

func weight(l Line) int {
	switch {
	case l.Mark == MarkCycle:
		return 3
	case l.Mark == MarkNew:
		return 2
	case l.Back:
		return 1
	}
	return 0
}
